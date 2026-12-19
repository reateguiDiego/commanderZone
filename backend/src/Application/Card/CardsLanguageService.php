<?php

namespace App\Application\Card;

use App\Domain\Localization\LanguageCatalog;
use Doctrine\DBAL\ArrayParameterType;
use Doctrine\DBAL\Connection;
use Symfony\Component\DependencyInjection\Attribute\Autowire;
use Symfony\Contracts\Cache\CacheInterface;
use Symfony\Contracts\Cache\ItemInterface;

final readonly class CardsLanguageService
{
    private const COVERAGE_CACHE_TTL_SECONDS = 30 * 24 * 60 * 60;
    private const SIGNATURE_CACHE_TTL_SECONDS = 60;
    private const COVERAGE_SQL = <<<'SQL'
SELECT lang, COUNT(coverage_name) AS distinct_card_names
FROM (
    SELECT DISTINCT lang, COALESCE(NULLIF(BTRIM(printed_name), ''), BTRIM(name)) AS coverage_name
    FROM card_print_locale
    WHERE lang IS NOT NULL AND lang NOT IN (:commonPrintLanguages)
) AS names_by_language
GROUP BY lang
ORDER BY distinct_card_names DESC, lang ASC
SQL;
    private const LANGUAGE_LABELS = [
        'en' => 'Ingles',
        'fr' => 'Frances',
        'de' => 'Aleman',
        'it' => 'Italiano',
        'es' => 'Espanol',
        'ja' => 'Japones',
        'zhs' => 'Chino simplificado',
        'pt' => 'Portugues',
        'ru' => 'Ruso',
        'ko' => 'Coreano',
        'zht' => 'Chino tradicional',
        'nl' => 'Holandes',
        'ca' => 'Catalan',
    ];

    public function __construct(
        private Connection $connection,
        private CacheInterface $cache,
        #[Autowire('%kernel.environment%')]
        private string $environment,
    )
    {
    }

    /**
     * @return list<array{code:string,label:string,distinctCardNames:int,percentageOfEnglish:float}>
     */
    public function languageCoverage(): array
    {
        if ($this->environment === 'test') {
            return $this->resolveLanguageCoverage();
        }

        return $this->cache->get(
            'cards.languages.coverage.'.$this->coverageCacheSignature(),
            function (ItemInterface $item): array {
                $item->expiresAfter(self::COVERAGE_CACHE_TTL_SECONDS);

                return $this->resolveLanguageCoverage();
            },
            0.0,
        );
    }

    /**
     * @return list<array{code:string,label:string,distinctCardNames:int,percentageOfEnglish:float}>
     */
    private function resolveLanguageCoverage(): array
    {
        $rows = $this->connection->executeQuery(
            self::COVERAGE_SQL,
            ['commonPrintLanguages' => LanguageCatalog::commonPrintLanguages()],
            ['commonPrintLanguages' => ArrayParameterType::STRING],
        )->fetchAllAssociative();

        $englishCount = $this->englishCount($rows);

        return array_map(
            fn (array $row): array => $this->coverageRow($row, $englishCount),
            $rows,
        );
    }

    /** Rebuild outside HTTP traffic, after a catalog update or deployment. */
    public function warmCoverage(): array
    {
        $signature = $this->resolveCoverageCacheSignature();
        $result = $this->resolveLanguageCoverage();
        $this->cache->get('cards.languages.coverage.'.$signature, static function (ItemInterface $item) use ($result): array {
            $item->expiresAfter(self::COVERAGE_CACHE_TTL_SECONDS);

            return $result;
        }, INF);
        $this->cache->delete('cards.languages.signature.v2');

        return $result;
    }

    private function coverageCacheSignature(): string
    {
        // A transactional statement trigger tracks all catalog writers. Checking
        // freshness reads one row, including when this minute-long cache expires.
        return $this->cache->get('cards.languages.signature.v2', function (ItemInterface $item): string {
            $item->expiresAfter(self::SIGNATURE_CACHE_TTL_SECONDS);

            return $this->resolveCoverageCacheSignature();
        });
    }

    private function resolveCoverageCacheSignature(): string
    {
        $row = $this->connection->executeQuery(
            'SELECT revision FROM card_locale_revision WHERE id = 1',
        )->fetchAssociative();

        if ($row === false) {
            throw new \RuntimeException('Locale catalog revision is missing.');
        }

        return 'revision-v2-'.$row['revision'];
    }

    /**
     * @param list<array<string,mixed>> $rows
     */
    private function englishCount(array $rows): int
    {
        foreach ($rows as $row) {
            if (($row['lang'] ?? null) === LanguageCatalog::DEFAULT_LANGUAGE) {
                return (int) ($row['distinct_card_names'] ?? 0);
            }
        }

        return 0;
    }

    /**
     * @param array<string,mixed> $row
     *
     * @return array{code:string,label:string,distinctCardNames:int,percentageOfEnglish:float}
     */
    private function coverageRow(array $row, int $englishCount): array
    {
        $code = (string) ($row['lang'] ?? '');
        $count = (int) ($row['distinct_card_names'] ?? 0);

        return [
            'code' => $code,
            'label' => self::LANGUAGE_LABELS[$code] ?? $code,
            'distinctCardNames' => $count,
            'percentageOfEnglish' => $englishCount > 0 ? round(($count / $englishCount) * 100, 2) : 0.0,
        ];
    }
}
