<?php

namespace App\Application\Card;

use App\Domain\Localization\LanguageCatalog;
use Doctrine\DBAL\ArrayParameterType;
use Doctrine\DBAL\Connection;

/**
 * Resolves localized card payloads in batches without hydrating ORM candidates.
 */
final class CardLocalizedPayloadResolver
{
    private const SOURCE_FIELDS = [
        'scryfallId',
        'name',
        'printedName',
        'lang',
        'imageUris',
        'cardFaces',
        'typeLine',
        'manaCost',
        'oracleText',
    ];
    private const IMAGE_ONLY_SOURCE_FIELDS = [
        'scryfallId',
        'imageUris',
        'cardFaces',
    ];

    private ?bool $printTablesAvailable = null;
    /** @var array<string,array<string,array<string,mixed>|null>>|null */
    private ?array $candidateCache = null;
    /** @var array<string,array<string,mixed>|null>|null */
    private ?array $sourceCache = null;
    /** @var array<string,array<string,mixed>|null>|null */
    private ?array $payloadCache = null;

    /** Share sources, selections and payloads only within one explicit read operation. */
    public function withCandidateCache(callable $operation): mixed
    {
        if ($this->candidateCache !== null) {
            return $operation();
        }
        $this->candidateCache = [];
        $this->sourceCache = [];
        $this->payloadCache = [];
        try {
            return $operation();
        } finally {
            $this->candidateCache = null;
            $this->sourceCache = null;
            $this->payloadCache = null;
        }
    }

    public function __construct(private readonly Connection $connection)
    {
    }

    /**
     * @param list<string> $scryfallIds
     * @param list<string> $requestedLanguages
     *
     * @return array<string,array<string,array<string,mixed>>>
     */
    public function buildLocalizedLookupForScryfallIds(array $scryfallIds, array $requestedLanguages): array
    {
        return $this->buildLocalizedLookup(
            $scryfallIds,
            $requestedLanguages,
            self::SOURCE_FIELDS,
            true,
        );
    }

    /**
     * @param list<string> $scryfallIds
     * @param list<string> $requestedLanguages
     *
     * @return array<string,array<string,array<string,mixed>>>
     */
    public function buildLocalizedImageLookupForScryfallIds(array $scryfallIds, array $requestedLanguages): array
    {
        return $this->buildLocalizedLookup(
            $scryfallIds,
            $requestedLanguages,
            self::IMAGE_ONLY_SOURCE_FIELDS,
            false,
        );
    }

    /**
     * Resolve display names without loading card images, rules text or faces.
     *
     * @param list<string> $scryfallIds
     * @return array<string,string>
     */
    public function displayNamesForScryfallIds(array $scryfallIds, string $language): array
    {
        $language = LanguageCatalog::normalize($language);
        $ids = array_values(array_unique(array_filter($scryfallIds, static fn (string $id): bool => $id !== '')));
        if ($language === null || !LanguageCatalog::isSupported($language) || $ids === []) {
            return [];
        }

        $candidates = $this->fetchExactCandidates($ids, [$language]);
        $references = [];
        foreach ($candidates as $sourceId => $byLanguage) {
            $candidate = $byLanguage[$language] ?? null;
            if ($candidate !== null && $this->isUsableCandidate($candidate, $language)) {
                $reference = $this->candidateReference($candidate);
                if ($reference !== null) {
                    $references[$sourceId] = $reference;
                }
            }
        }
        if ($references === []) {
            return [];
        }

        $pairs = [];
        foreach (array_unique($references) as $reference) {
            [$id, $lang] = explode('|', $reference, 2);
            $pairs[] = ['id' => $id, 'lang' => $lang];
        }
        $parameters = ['pairs' => json_encode($pairs, JSON_THROW_ON_ERROR)];
        $names = [];
        if ($this->printTablesAvailable()) {
            $rows = $this->connection->executeQuery(sprintf(<<<'SQL'
SELECT l.print_scryfall_id AS id, l.lang, %s AS display_name
FROM jsonb_to_recordset(CAST(:pairs AS jsonb)) AS requested(id text, lang text)
INNER JOIN card_print_locale l ON l.print_scryfall_id = requested.id AND l.lang = requested.lang
SQL, $this->displayNameSql('l')), $parameters)->fetchAllAssociative();
            foreach ($rows as $row) {
                $names[$row['id'].'|'.$row['lang']] = $row['display_name'];
            }
        }
        $missing = array_values(array_filter($pairs, static fn (array $pair): bool => !isset($names[$pair['id'].'|'.$pair['lang']])));
        if ($missing !== []) {
            $rows = $this->connection->executeQuery(sprintf(<<<'SQL'
SELECT c.scryfall_id AS id, c.lang, %s AS display_name
FROM jsonb_to_recordset(CAST(:pairs AS jsonb)) AS requested(id text, lang text)
INNER JOIN card c ON c.scryfall_id = requested.id AND c.lang = requested.lang
SQL, $this->displayNameSql('c')), ['pairs' => json_encode($missing, JSON_THROW_ON_ERROR)])->fetchAllAssociative();
            foreach ($rows as $row) {
                $names[$row['id'].'|'.$row['lang']] = $row['display_name'];
            }
        }

        $result = [];
        foreach ($references as $sourceId => $reference) {
            if (is_string($names[$reference] ?? null) && trim($names[$reference]) !== '') {
                $result[$sourceId] = $names[$reference];
            }
        }

        return $result;
    }

    private function displayNameSql(string $alias): string
    {
        // The aliases are fixed at the call sites. Double-faced cards often have
        // printed names only inside card_faces.
        return sprintf(<<<'SQL'
COALESCE(NULLIF(BTRIM(%1$s.printed_name), ''),
    CASE WHEN json_array_length(%1$s.card_faces) > 1 THEN (
        SELECT string_agg(COALESCE(NULLIF(BTRIM(face->>'printed_name'), ''),
            NULLIF(BTRIM(face->>'printedName'), ''), face->>'name'), ' // ' ORDER BY position)
        FROM json_array_elements(%1$s.card_faces) WITH ORDINALITY AS faces(face, position)
        HAVING bool_or(COALESCE(NULLIF(BTRIM(face->>'printed_name'), ''),
            NULLIF(BTRIM(face->>'printedName'), '')) IS NOT NULL)
    ) END, %1$s.name)
SQL, $alias);
    }

    /**
     * @param list<string> $scryfallIds
     * @param list<string> $requestedLanguages
     * @param list<string> $fields
     *
     * @return array<string,array<string,array<string,mixed>>>
     */
    private function buildLocalizedLookup(array $scryfallIds, array $requestedLanguages, array $fields, bool $preferPrintedName): array
    {
        $languages = $this->normalizeRequestedLanguages($requestedLanguages);
        $sourceIds = array_values(array_unique(array_filter(
            array_map(static fn (mixed $id): string => trim((string) $id), $scryfallIds),
            static fn (string $id): bool => $id !== '',
        )));
        if ($languages === [] || $sourceIds === []) {
            return [];
        }

        $sources = $this->fetchSources($sourceIds);
        if ($sources === []) {
            return [];
        }

        $lookupLanguages = array_values(array_unique([...$languages, LanguageCatalog::DEFAULT_LANGUAGE]));
        $exactCandidates = $this->fetchExactCandidates(array_keys($sources), $lookupLanguages);
        $selectedReferences = [];

        $localizedLookup = [];
        foreach ($languages as $language) {
            foreach ($sources as $scryfallId => $source) {
                $selectedReference = $this->preferredCandidateReference($exactCandidates[$scryfallId] ?? [], $language);
                if ($selectedReference === null) {
                    $localizedLookup[$language][$scryfallId] = $this->payloadFromRow($source, $fields, $preferPrintedName);
                    continue;
                }

                $selectedReferences[$selectedReference] = true;
                $localizedLookup[$language][$scryfallId] = ['__selectedReference' => $selectedReference];
            }
        }

        $payloadsByReference = $this->fetchPayloadsByReference(array_keys($selectedReferences));
        foreach ($localizedLookup as $language => $cards) {
            foreach ($cards as $scryfallId => $payload) {
                if (!is_array($payload) || !isset($payload['__selectedReference'])) {
                    continue;
                }

                $reference = (string) $payload['__selectedReference'];
                $source = $sources[$scryfallId] ?? null;
                if (!is_array($source)) {
                    continue;
                }

                $row = $payloadsByReference[$reference] ?? $source;
                $localizedLookup[$language][$scryfallId] = $this->payloadFromRow($row, $fields, $preferPrintedName);
            }
        }

        return $localizedLookup;
    }

    /**
     * @param list<string> $scryfallIds
     *
     * @return array<string,array<string,mixed>>
     */
    private function fetchSources(array $scryfallIds): array
    {
        if ($this->sourceCache === null) {
            return $this->loadSources($scryfallIds);
        }

        $missing = array_diff_key(array_fill_keys($scryfallIds, true), $this->sourceCache);
        if ($missing !== []) {
            $loaded = $this->loadSources(array_keys($missing));
            $this->sourceCache += $loaded + array_fill_keys(array_keys($missing), null);
        }

        return array_filter(array_replace(array_fill_keys($scryfallIds, null), array_intersect_key($this->sourceCache, array_fill_keys($scryfallIds, true))));
    }

    private function loadSources(array $scryfallIds): array
    {
        $sources = [];
        if ($this->printTablesAvailable()) {
            $sources = $this->fetchSourcesFromPrintTables($scryfallIds);
        }

        $missingIds = array_values(array_diff($scryfallIds, array_keys($sources)));
        if ($missingIds === []) {
            return $sources;
        }

        $rows = $this->connection->executeQuery(
            <<<'SQL'
SELECT
    scryfall_id,
    normalized_name,
    set_code,
    collector_number,
    name,
    printed_name,
    lang,
    image_uris,
    card_faces,
    type_line,
    mana_cost,
    oracle_text,
    image_status
FROM card
WHERE scryfall_id IN (:ids)
SQL,
            ['ids' => $missingIds],
            ['ids' => ArrayParameterType::STRING],
        )->fetchAllAssociative();

        foreach ($rows as $row) {
            $scryfallId = trim((string) ($row['scryfall_id'] ?? ''));
            if ($scryfallId !== '') {
                $sources[$scryfallId] = $row;
            }
        }

        return $sources;
    }

    /**
     * @param list<string> $sourceIds
     * @param list<string> $languages
     *
     * @return array<string,array<string,array<string,mixed>>>
     */
    private function fetchExactCandidates(array $sourceIds, array $languages): array
    {
        $candidatesBySource = [];
        $pairs = [];
        foreach ($sourceIds as $sourceId) {
            foreach ($languages as $language) {
                if ($this->candidateCache !== null && array_key_exists($language, $this->candidateCache[$sourceId] ?? [])) {
                    $cached = $this->candidateCache[$sourceId][$language];
                    if ($cached !== null) {
                        $this->indexCandidate($candidatesBySource, $cached);
                    }
                } else {
                    $pairs[] = ['id' => $sourceId, 'lang' => $language];
                }
            }
        }
        $pending = $pairs;
        $methods = $this->printTablesAvailable()
            ? ['fetchExactCandidatesFromPrintTables', 'fetchExactCandidatesFromLegacy', 'fetchFallbackCandidatesByNormalizedNameFromPrintTables', 'fetchFallbackCandidatesByNormalizedNameFromLegacy']
            : ['fetchExactCandidatesFromLegacy', 'fetchFallbackCandidatesByNormalizedNameFromLegacy'];
        foreach ($methods as $method) {
            if ($pending === []) {
                break;
            }
            foreach ($this->$method($pending) as $row) {
                $this->indexCandidate($candidatesBySource, $row);
            }
            $pending = array_values(array_filter($pending, static fn (array $pair): bool => !isset($candidatesBySource[$pair['id']][$pair['lang']])));
        }
        if ($this->candidateCache !== null) {
            foreach ($pairs as $pair) {
                $this->candidateCache[$pair['id']][$pair['lang']] = $candidatesBySource[$pair['id']][$pair['lang']] ?? null;
            }
        }
        return $candidatesBySource;
    }

    /**
     * @param array<string,array<string,array<string,mixed>>> $candidatesBySource
     * @param array<string,mixed> $row
     */
    private function indexCandidate(array &$candidatesBySource, array $row): void
    {
        $sourceScryfallId = trim((string) ($row['source_scryfall_id'] ?? ''));
        $lang = trim((string) ($row['lang'] ?? ''));
        if ($sourceScryfallId === '' || $lang === '') {
            return;
        }

        $candidatesBySource[$sourceScryfallId][$lang] ??= $row;
    }

    /**
     * @param array<string,array<string,mixed>> $candidatesByLanguage
     */
    private function preferredCandidateReference(array $candidatesByLanguage, string $requestedLanguage): ?string
    {
        $exactRequested = $candidatesByLanguage[$requestedLanguage] ?? null;
        if ($exactRequested !== null && $this->isUsableCandidate($exactRequested, $requestedLanguage)) {
            return $this->candidateReference($exactRequested);
        }

        $exactEnglish = $candidatesByLanguage[LanguageCatalog::DEFAULT_LANGUAGE] ?? null;
        if ($exactEnglish !== null && $this->isUsableCandidate($exactEnglish, LanguageCatalog::DEFAULT_LANGUAGE)) {
            return $this->candidateReference($exactEnglish);
        }

        return null;
    }

    /**
     * @param array<string,mixed> $candidate
     */
    private function candidateReference(array $candidate): ?string
    {
        $scryfallId = $this->nullableString($candidate['candidate_scryfall_id'] ?? null);
        $lang = $this->nullableString($candidate['lang'] ?? null);
        if ($scryfallId === null || $lang === null) {
            return null;
        }

        return $scryfallId.'|'.$lang;
    }

    /**
     * @param array<string,mixed> $candidate
     */
    private function isUsableCandidate(array $candidate, string $requestedLanguage): bool
    {
        if ($this->nullableString($candidate['lang'] ?? null) !== $requestedLanguage) {
            return false;
        }

        return !$this->isImageStatusUnavailable($candidate['image_status'] ?? null);
    }

    private function isImageStatusUnavailable(mixed $value): bool
    {
        $status = $this->nullableString($value);
        if ($status === null) {
            return false;
        }

        return in_array(strtolower($status), ['missing', 'placeholder'], true);
    }

    /**
     * @param list<string> $references
     *
     * @return array<string,array<string,mixed>>
     */
    private function fetchPayloadsByReference(array $references): array
    {
        if ($this->payloadCache === null) {
            return $this->loadPayloadsByReference($references);
        }

        $missing = array_diff_key(array_fill_keys($references, true), $this->payloadCache);
        if ($missing !== []) {
            $loaded = $this->loadPayloadsByReference(array_keys($missing));
            $this->payloadCache += $loaded + array_fill_keys(array_keys($missing), null);
        }

        return array_filter(array_intersect_key($this->payloadCache, array_fill_keys($references, true)));
    }

    private function loadPayloadsByReference(array $references): array
    {
        if ($references === []) {
            return [];
        }

        $ids = [];
        $languages = [];
        $pairs = [];
        foreach ($references as $reference) {
            [$scryfallId, $lang] = explode('|', $reference, 2) + [null, null];
            if (is_string($scryfallId) && is_string($lang) && trim($scryfallId) !== '' && trim($lang) !== '') {
                $ids[$scryfallId] = true;
                $languages[$lang] = true;
                $pairs[] = ['id' => $scryfallId, 'lang' => $lang];
            }
        }

        if ($ids === [] || $languages === []) {
            return [];
        }

        $payloads = [];
        if ($this->printTablesAvailable()) {
            $rows = $this->connection->executeQuery(
                <<<'SQL'
SELECT
    p.scryfall_id,
    l.lang,
    l.name,
    l.printed_name,
    l.image_uris,
    l.card_faces,
    l.type_line,
    l.mana_cost,
    l.oracle_text
FROM card_print p
INNER JOIN card_print_locale l ON l.print_scryfall_id = p.scryfall_id
WHERE p.scryfall_id IN (:ids)
  AND l.lang IN (:languages)
  AND EXISTS (
      SELECT 1 FROM jsonb_to_recordset(CAST(:pairs AS jsonb)) AS requested(id text, lang text)
      WHERE requested.id = p.scryfall_id AND requested.lang = l.lang
  )
SQL,
                [
                    'ids' => array_keys($ids),
                    'languages' => array_keys($languages),
                    'pairs' => json_encode($pairs, JSON_THROW_ON_ERROR),
                ],
                [
                    'ids' => ArrayParameterType::STRING,
                    'languages' => ArrayParameterType::STRING,
                ],
            )->fetchAllAssociative();

            foreach ($rows as $row) {
                $scryfallId = trim((string) ($row['scryfall_id'] ?? ''));
                $lang = trim((string) ($row['lang'] ?? ''));
                if ($scryfallId !== '' && $lang !== '') {
                    $payloads[$scryfallId.'|'.$lang] = $row;
                }
            }
        }

        $missingById = [];
        $missingPairs = [];
        foreach ($references as $reference) {
            if (!isset($payloads[$reference])) {
                [$scryfallId, $lang] = explode('|', $reference, 2) + [null, null];
                if (is_string($scryfallId) && trim($scryfallId) !== '') {
                    $missingById[$scryfallId] = true;
                    $missingPairs[] = ['id' => $scryfallId, 'lang' => $lang];
                }
            }
        }
        if ($missingById === []) {
            return $payloads;
        }

        $legacyRows = $this->connection->executeQuery(
            <<<'SQL'
SELECT
    scryfall_id,
    lang,
    name,
    printed_name,
    image_uris,
    card_faces,
    type_line,
    mana_cost,
    oracle_text
FROM card
WHERE scryfall_id IN (:ids)
  AND lang IN (:languages)
  AND EXISTS (
      SELECT 1 FROM jsonb_to_recordset(CAST(:pairs AS jsonb)) AS requested(id text, lang text)
      WHERE requested.id = card.scryfall_id AND requested.lang = card.lang
  )
SQL,
            [
                'ids' => array_keys($missingById),
                'languages' => array_keys($languages),
                'pairs' => json_encode($missingPairs, JSON_THROW_ON_ERROR),
            ],
            [
                'ids' => ArrayParameterType::STRING,
                'languages' => ArrayParameterType::STRING,
            ],
        )->fetchAllAssociative();

        foreach ($legacyRows as $row) {
            $scryfallId = trim((string) ($row['scryfall_id'] ?? ''));
            $lang = trim((string) ($row['lang'] ?? ''));
            if ($scryfallId !== '' && $lang !== '') {
                $payloads[$scryfallId.'|'.$lang] ??= $row;
            }
        }

        return $payloads;
    }

    /**
     * @param array<string,mixed> $row
     *
     * @return array<string,mixed>
     */
    private function payloadFromRow(array $row, array $fields = self::SOURCE_FIELDS, bool $preferPrintedName = true): array
    {
        $faces = in_array('cardFaces', $fields, true) ? $this->decodeJsonArray($row['card_faces'] ?? []) : [];
        $payload = [];
        foreach ($fields as $field) {
            $payload[$field] = match ($field) {
                'imageUris' => $this->decodeJsonArray($row['image_uris'] ?? []),
                'cardFaces' => $this->normalizeCardFaces($faces, $preferPrintedName),
                default => $this->nullableString($row[$this->snakeCase($field)] ?? null),
            };
        }

        if ($preferPrintedName && in_array('name', $fields, true)) {
            $displayName = trim((string) ($payload['printedName'] ?? ''));
            if ($displayName === '') {
                $displayName = $this->printedNameFromFaces($faces) ?? '';
                if ($displayName !== '') {
                    $payload['printedName'] = $displayName;
                }
            }
            $payload['name'] = $displayName !== '' ? $displayName : (string) ($payload['name'] ?? '');
        }

        return $payload;
    }

    /**
     * @param list<mixed> $faces
     *
     * @return list<array<string,mixed>>
     */
    private function normalizeCardFaces(array $faces, bool $preferPrintedName): array
    {
        $normalized = [];
        foreach ($faces as $face) {
            if (!is_array($face)) {
                continue;
            }

            $normalized[] = [
                'name' => ($preferPrintedName ? $this->facePrintedName($face) : null)
                    ?? $this->nullableString($face['name'] ?? null),
                'manaCost' => $this->nullableString($face['manaCost'] ?? $face['mana_cost'] ?? null),
                'typeLine' => $this->nullableString($face['typeLine'] ?? $face['type_line'] ?? null),
                'oracleText' => $this->nullableString($face['oracleText'] ?? $face['oracle_text'] ?? null),
                'power' => $this->nullableString($face['power'] ?? null),
                'toughness' => $this->nullableString($face['toughness'] ?? null),
                'loyalty' => $this->nullableString($face['loyalty'] ?? null),
                'colors' => is_array($face['colors'] ?? null) ? array_values($face['colors']) : [],
                'imageUris' => is_array($face['imageUris'] ?? null)
                    ? $face['imageUris']
                    : (is_array($face['image_uris'] ?? null) ? $face['image_uris'] : []),
            ];
        }

        return $normalized;
    }

    /** @param list<mixed> $faces */
    private function printedNameFromFaces(array $faces): ?string
    {
        if (count($faces) < 2) {
            return null;
        }

        $names = [];
        $hasPrintedName = false;
        foreach ($faces as $face) {
            if (!is_array($face)) {
                continue;
            }
            $printedName = $this->facePrintedName($face);
            $hasPrintedName = $hasPrintedName || $printedName !== null;
            $name = $printedName ?? $this->nullableString($face['name'] ?? null);
            if ($name !== null) {
                $names[] = $name;
            }
        }

        return $hasPrintedName && $names !== [] ? implode(' // ', $names) : null;
    }

    /** @param array<string,mixed> $face */
    private function facePrintedName(array $face): ?string
    {
        return $this->nullableString($face['printed_name'] ?? null)
            ?? $this->nullableString($face['printedName'] ?? null);
    }

    /**
     * @param list<string> $scryfallIds
     *
     * @return array<string,array<string,mixed>>
     */
    private function fetchSourcesFromPrintTables(array $scryfallIds): array
    {
        $rows = $this->connection->executeQuery(
            <<<'SQL'
SELECT
    p.scryfall_id,
    p.normalized_name,
    p.set_code,
    p.collector_number,
    p.default_name AS name,
    NULL::VARCHAR AS printed_name,
    COALESCE(p.default_lang, 'en') AS lang,
    p.default_image_uris AS image_uris,
    p.default_card_faces AS card_faces,
    p.default_type_line AS type_line,
    p.default_mana_cost AS mana_cost,
    p.default_oracle_text AS oracle_text,
    NULL::VARCHAR AS image_status
FROM card_print p
WHERE p.scryfall_id IN (:ids)
SQL,
            ['ids' => $scryfallIds],
            ['ids' => ArrayParameterType::STRING],
        )->fetchAllAssociative();

        $sources = [];
        foreach ($rows as $row) {
            $scryfallId = trim((string) ($row['scryfall_id'] ?? ''));
            if ($scryfallId !== '') {
                $sources[$scryfallId] = $row;
            }
        }

        return $sources;
    }

    /**
     * @param list<array{id:string,lang:string}> $pairs
     *
     * @return list<array<string,mixed>>
     */
    private function fetchExactCandidatesFromPrintTables(array $pairs): array
    {
        return $this->connection->executeQuery(
            <<<'SQL'
SELECT DISTINCT ON (source.scryfall_id, l.lang)
    source.scryfall_id AS source_scryfall_id,
    target.scryfall_id AS candidate_scryfall_id,
    l.lang,
    l.image_status
FROM jsonb_to_recordset(CAST(:pairs AS jsonb)) AS requested(id text, lang text)
INNER JOIN card_print source ON source.scryfall_id = requested.id
INNER JOIN card_print target
    ON target.set_code = source.set_code
   AND target.collector_number = source.collector_number
INNER JOIN card_print_locale l ON l.print_scryfall_id = target.scryfall_id
WHERE l.lang = requested.lang
ORDER BY
    source.scryfall_id ASC,
    l.lang ASC,
    CASE
        WHEN target.scryfall_id = source.scryfall_id THEN 0
        ELSE 1
    END ASC,
    CASE
        WHEN LOWER(COALESCE(l.image_status, '')) IN ('missing', 'placeholder') THEN 1
        ELSE 0
    END ASC,
    target.scryfall_id ASC
SQL,
            ['pairs' => json_encode($pairs, JSON_THROW_ON_ERROR)],
        )->fetchAllAssociative();
    }

    /**
     * @param list<array{id:string,lang:string}> $pairs
     *
     * @return list<array<string,mixed>>
     */
    private function fetchExactCandidatesFromLegacy(array $pairs): array
    {
        return $this->connection->executeQuery(
            <<<'SQL'
SELECT DISTINCT ON (source.scryfall_id, candidate.lang)
    source.scryfall_id AS source_scryfall_id,
    candidate.scryfall_id AS candidate_scryfall_id,
    candidate.lang,
    candidate.image_status
FROM jsonb_to_recordset(CAST(:pairs AS jsonb)) AS requested(id text, lang text)
INNER JOIN card source ON source.scryfall_id = requested.id
INNER JOIN card candidate
    ON candidate.set_code = source.set_code
   AND candidate.collector_number = source.collector_number
WHERE candidate.lang = requested.lang
ORDER BY
    source.scryfall_id ASC,
    candidate.lang ASC,
    CASE
        WHEN candidate.scryfall_id = source.scryfall_id THEN 0
        ELSE 1
    END ASC,
    CASE
        WHEN LOWER(COALESCE(candidate.image_status, '')) IN ('missing', 'placeholder') THEN 1
        ELSE 0
    END ASC,
    candidate.scryfall_id ASC
SQL,
            ['pairs' => json_encode($pairs, JSON_THROW_ON_ERROR)],
        )->fetchAllAssociative();
    }

    /**
     * @param list<array{id:string,lang:string}> $pairs
     *
     * @return list<array<string,mixed>>
     */
    private function fetchFallbackCandidatesByNormalizedNameFromPrintTables(array $pairs): array
    {
        // Separate quality tiers so the ordered index can stop at the first usable
        // printing. The unavailable tier runs only when no usable image exists.
        return $this->connection->executeQuery(
            <<<'SQL'
SELECT source.scryfall_id AS source_scryfall_id,
       COALESCE(usable.scryfall_id, unavailable.scryfall_id) AS candidate_scryfall_id,
       requested.lang,
       CASE WHEN usable.scryfall_id IS NOT NULL THEN usable.image_status ELSE unavailable.image_status END AS image_status
FROM jsonb_to_recordset(CAST(:pairs AS jsonb)) AS requested(id text, lang text)
INNER JOIN card_print source ON source.scryfall_id = requested.id
LEFT JOIN LATERAL (
    SELECT candidate.scryfall_id, l.image_status
    FROM card_print candidate
    INNER JOIN card_print_locale l ON l.print_scryfall_id = candidate.scryfall_id AND l.lang = requested.lang
    WHERE candidate.normalized_name = source.normalized_name
      AND LOWER(COALESCE(l.image_status, '')) NOT IN ('missing', 'placeholder')
    ORDER BY candidate.set_code ASC, candidate.collector_number ASC, candidate.scryfall_id ASC
    LIMIT 1
) usable ON true
LEFT JOIN LATERAL (
    SELECT candidate.scryfall_id, l.image_status
    FROM card_print candidate
    INNER JOIN card_print_locale l ON l.print_scryfall_id = candidate.scryfall_id AND l.lang = requested.lang
    WHERE usable.scryfall_id IS NULL
      AND candidate.normalized_name = source.normalized_name
      AND LOWER(COALESCE(l.image_status, '')) IN ('missing', 'placeholder')
    ORDER BY candidate.set_code ASC, candidate.collector_number ASC, candidate.scryfall_id ASC
    LIMIT 1
) unavailable ON true
WHERE COALESCE(usable.scryfall_id, unavailable.scryfall_id) IS NOT NULL
SQL,
            ['pairs' => json_encode($pairs, JSON_THROW_ON_ERROR)],
        )->fetchAllAssociative();
    }

    /**
     * @param list<array{id:string,lang:string}> $pairs
     *
     * @return list<array<string,mixed>>
     */
    private function fetchFallbackCandidatesByNormalizedNameFromLegacy(array $pairs): array
    {
        return $this->connection->executeQuery(
            <<<'SQL'
SELECT DISTINCT ON (source.scryfall_id, candidate.lang)
    source.scryfall_id AS source_scryfall_id,
    candidate.scryfall_id AS candidate_scryfall_id,
    candidate.lang,
    candidate.image_status
FROM jsonb_to_recordset(CAST(:pairs AS jsonb)) AS requested(id text, lang text)
INNER JOIN card source ON source.scryfall_id = requested.id
INNER JOIN card candidate
    ON candidate.normalized_name = source.normalized_name
WHERE candidate.lang = requested.lang
ORDER BY
    source.scryfall_id ASC,
    candidate.lang ASC,
    CASE
        WHEN LOWER(COALESCE(candidate.image_status, '')) IN ('missing', 'placeholder') THEN 1
        ELSE 0
    END ASC,
    candidate.set_code ASC,
    candidate.collector_number ASC
SQL,
            ['pairs' => json_encode($pairs, JSON_THROW_ON_ERROR)],
        )->fetchAllAssociative();
    }

    /**
     * @return list<string>
     */
    private function normalizeRequestedLanguages(array $requestedLanguages): array
    {
        $languages = [];
        foreach ($requestedLanguages as $language) {
            if (!is_string($language)) {
                continue;
            }

            $normalized = LanguageCatalog::normalize($language);
            if ($normalized !== null && LanguageCatalog::isSupported($normalized)) {
                $languages[$normalized] = true;
            }
        }

        return array_keys($languages);
    }

    private function decodeJsonArray(mixed $value): array
    {
        if (is_array($value)) {
            return $value;
        }

        if (!is_string($value) || trim($value) === '') {
            return [];
        }

        $decoded = json_decode($value, true);

        return is_array($decoded) ? $decoded : [];
    }

    private function nullableString(mixed $value): ?string
    {
        if (!is_scalar($value)) {
            return null;
        }

        $value = trim((string) $value);

        return $value === '' ? null : $value;
    }

    private function snakeCase(string $field): string
    {
        return strtolower(preg_replace('/([a-z])([A-Z])/', '$1_$2', $field) ?? $field);
    }

    private function printTablesAvailable(): bool
    {
        if ($this->printTablesAvailable !== null) {
            return $this->printTablesAvailable;
        }

        try {
            $cardPrint = $this->connection->fetchOne("SELECT to_regclass('public.card_print')");
            $cardPrintLocale = $this->connection->fetchOne("SELECT to_regclass('public.card_print_locale')");

            $this->printTablesAvailable = is_string($cardPrint)
                && $cardPrint !== ''
                && is_string($cardPrintLocale)
                && $cardPrintLocale !== '';
        } catch (\Throwable) {
            $this->printTablesAvailable = false;
        }

        return $this->printTablesAvailable;
    }
}
