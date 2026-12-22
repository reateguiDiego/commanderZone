<?php

namespace App\UI\Http;

use App\Application\Deck\DeckAnalysisService;
use App\Application\Deck\DeckAnalysisSnapshotService;
use App\Application\Deck\DeckAdvancedAnalysisImageLocalizer;
use App\Application\Deck\DeckAdvancedAnalysisSnapshotService;
use App\Application\Deck\DeckAdvancedAnalyzerService;
use App\Application\Deck\DeckBracketSignalProvider;
use App\Application\Deck\OwnedDeckListQuery;
use App\Application\Deck\DeckEditorTokenSnapshotService;
use App\Application\Deck\DeckDerivedTokenResolver;
use App\Application\Deck\DeckFormatCatalog;
use App\Application\Deck\DeckValidator;
use App\Application\Deck\DecklistExporter;
use App\Application\Deck\DecklistParser;
use App\Application\Deck\DecklistPreviewer;
use App\Application\Deck\DeckNameAlreadyExists;
use App\Application\Deck\OwnedDeckDuplicator;
use App\Application\Card\CardLocalizationService;
use App\Application\Card\CardPrintVersionProvider;
use App\Domain\Localization\LanguageCatalog;
use App\Application\Card\CardResolver;
use App\Domain\Card\Card;
use App\Domain\Deck\Deck;
use App\Domain\Deck\DeckVisualCatalog;
use App\Domain\Deck\DeckCard;
use App\Domain\Deck\DeckFolder;
use App\Domain\Room\RoomPlayer;
use App\Domain\User\User;
use App\Infrastructure\Observability\RequestPerformanceContext;
use Doctrine\ORM\EntityManagerInterface;
use Symfony\Component\HttpFoundation\JsonResponse;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\Routing\Attribute\Route;
use Symfony\Component\Security\Http\Attribute\CurrentUser;

class DecksController extends ApiController
{
    private const MAX_DECK_NAME_LENGTH = 20;

    #[Route('/decks', methods: ['GET'])]
    public function list(Request $request, #[CurrentUser] User $user, EntityManagerInterface $entityManager, CardLocalizationService $localization, OwnedDeckListQuery $query): JsonResponse
    {
        $filterFolder = $request->query->has('folderId');
        $folderId = $request->query->getString('folderId');
        $folderId = $folderId === '' || $folderId === 'null' ? null : $folderId;
        if ($filterFolder && $folderId !== null && !$this->ownedFolder($folderId, $user, $entityManager)) {
            return $this->fail('Folder not found.', 404);
        }
        $limit = $request->query->getString('limit', '50');
        if (!ctype_digit($limit) || (int) $limit < 1 || (int) $limit > 100) {
            return $this->fail('Limit must be between 1 and 100.');
        }
        try {
            $page = $query->page($user->id(), $folderId, $filterFolder, (int) $limit,
                $request->query->has('cursor') ? $request->query->getString('cursor') : null, [
                    'q' => $request->query->getString('q'), 'color' => $request->query->getString('color', 'all'),
                    'bracket' => $request->query->getString('bracket', 'all'),
                    'sort' => $request->query->getString('sort', 'updated-desc'),
                ]);
        } catch (\InvalidArgumentException $error) {
            return $this->fail($error->getMessage());
        }
        $commanders = [];
        foreach ($page['data'] as $deck) array_push($commanders, ...$deck['commanders']);
        $localized = $this->localizeDeckCardPayloads($commanders, $user, $localization);
        $offset = 0;
        foreach ($page['data'] as &$deck) {
            $count = count($deck['commanders']);
            $deck['commanders'] = array_slice($localized, $offset, $count);
            $offset += $count;
        }
        unset($deck);

        return $this->json($page);
    }

    #[Route('/decks/summary', methods: ['GET'], priority: 10)]
    public function summary(#[CurrentUser] User $user, OwnedDeckListQuery $query): JsonResponse
    {
        return $this->json($query->summary($user->id()));
    }

    #[Route('/decks', methods: ['POST'])]
    public function create(Request $request, #[CurrentUser] User $user, EntityManagerInterface $entityManager, CardLocalizationService $localization): JsonResponse
    {
        $payload = $this->payload($request);
        $name = trim((string) ($payload['name'] ?? ''));
        $nameError = $this->deckNameError($name);
        if ($nameError !== null) {
            return $this->fail($nameError);
        }

        $deck = new Deck($user, $name);
        $deckFormat = $this->deckFormatFromPayload($payload);
        if ($deckFormat === false) {
            return $this->fail('Deck format is invalid.');
        }
        $deck->setFormat($deckFormat);
        $deck->setVisibility($this->visibilityFromPayload($payload));
        $folder = $this->folderFromPayload($payload, $user, $entityManager);
        if ($folder === false) {
            return $this->fail('Folder not found.', 404);
        }
        $deck->moveToFolder($folder);
        $visualsError = $this->applyDeckVisualsPayload($deck, $payload);
        if ($visualsError !== null) {
            return $this->fail($visualsError);
        }
        $this->ensureUniqueSlug($deck, $entityManager);
        $entityManager->persist($deck);
        $entityManager->flush();

        return $this->json(['deck' => $this->localizeDeckPayload($deck->toArray(true), $user, $localization)], 201);
    }

    #[Route('/decks/{id}/duplicate', methods: ['POST'])]
    public function duplicate(
        string $id,
        Request $request,
        #[CurrentUser] User $user,
        EntityManagerInterface $entityManager,
        CardLocalizationService $localization,
        OwnedDeckDuplicator $duplicator,
    ): JsonResponse {
        $source = $this->ownedDeck($id, $user, $entityManager);
        if (!$source instanceof Deck) {
            return $this->fail('Deck not found.', 404);
        }

        $payload = $this->payload($request);
        $name = trim((string) ($payload['name'] ?? ''));
        $nameError = $this->deckNameError($name);
        if ($nameError !== null) {
            return $this->fail($nameError);
        }

        $folder = array_key_exists('folderId', $payload)
            ? $this->folderFromPayload($payload, $user, $entityManager)
            : $source->folder();
        if ($folder === false) {
            return $this->fail('Folder not found.', 404);
        }

        $visibility = $payload['visibility'] ?? $source->visibility();
        if (!is_string($visibility) || !in_array($visibility, [Deck::VISIBILITY_PRIVATE, Deck::VISIBILITY_PUBLIC], true)) {
            return $this->fail('Deck visibility is invalid.');
        }

        $backgroundName = trim((string) ($payload['backgroundName'] ?? $source->backgroundName()));
        if (!DeckVisualCatalog::isSupportedBackgroundName($backgroundName)) {
            return $this->fail('Deck background is invalid.');
        }

        $sleevesName = trim((string) ($payload['sleevesName'] ?? $source->sleevesName()));
        if (!DeckVisualCatalog::isSupportedSleevesName($sleevesName)) {
            return $this->fail('Deck sleeves are invalid.');
        }

        try {
            $copy = $duplicator->duplicate($source, $name, $folder, $visibility, $backgroundName, $sleevesName);
        } catch (DeckNameAlreadyExists $error) {
            return $this->fail($error->getMessage(), 409, ['code' => 'deck.name_taken']);
        }

        return $this->json([
            'deck' => $this->localizeDeckPayload($copy->toArray(true), $user, $localization),
        ], 201);
    }

    #[Route('/decks/quick-build', methods: ['POST'])]
    public function quickBuild(Request $request, #[CurrentUser] User $user, EntityManagerInterface $entityManager, CardResolver $cardResolver, CardLocalizationService $localization): JsonResponse
    {
        $payload = $this->payload($request);
        $name = trim((string) ($payload['name'] ?? ''));
        $nameError = $this->deckNameError($name);
        if ($nameError !== null) {
            return $this->fail($nameError);
        }

        $deck = new Deck($user, $name);
        $deckFormat = $this->deckFormatFromPayload($payload);
        if ($deckFormat === false) {
            return $this->fail('Deck format is invalid.');
        }
        $deck->setFormat($deckFormat);
        $folder = $this->folderFromPayload($payload, $user, $entityManager);
        if ($folder === false) {
            return $this->fail('Folder not found.', 404);
        }
        $deck->moveToFolder($folder);
        $entityManager->persist($deck);

        $missingCards = [];
        $cards = $payload['cards'] ?? [];
        if (is_array($cards)) {
            foreach ($cards as $index => $cardPayload) {
                if (!is_array($cardPayload)) {
                    continue;
                }
                $resolved = $cardResolver->resolveUnique($cardPayload);
                $card = $resolved['card'];
                if (!$card instanceof Card) {
                    $missingCards[] = $this->missingCardPayload($cardPayload, $index + 1, (string) $resolved['error'], $resolved['matches']);
                    continue;
                }

                $section = (string) ($cardPayload['section'] ?? DeckCard::SECTION_MAIN);
                if (!$this->isValidSection($section)) {
                    $section = DeckCard::SECTION_MAIN;
                }

                $deck->addOrIncrementCard($card, (int) ($cardPayload['quantity'] ?? 1), $section);
            }
        }

        $deck->setVisibility($this->visibilityFromPayload($payload));
        $visualsError = $this->applyDeckVisualsPayload($deck, $payload);
        if ($visualsError !== null) {
            return $this->fail($visualsError);
        }
        $this->ensureUniqueSlug($deck, $entityManager);
        $entityManager->flush();

        return $this->json([
            'deck' => $this->localizeDeckPayload($deck->toArray(true), $user, $localization),
            'missing' => $this->missingNames($missingCards),
            'missingCards' => $missingCards,
        ], 201);
    }

    #[Route('/decks/by-slug/{slug}', methods: ['GET'])]
    public function showBySlug(string $slug, #[CurrentUser] User $user, EntityManagerInterface $entityManager, CardLocalizationService $localization, RequestPerformanceContext $performance): JsonResponse
    {
        $performance->enableDeckSqlProfile($slug, $user->id());
        $deck = $performance->measure('deck.load', fn () => $this->ownedDeckBySlug($slug, $user, $entityManager));
        if (!$deck) {
            return $this->fail('Deck not found.', 404);
        }

        $performance->measure('deck.preload', fn () => $this->preloadDeckCards($deck, $entityManager));
        $payload = $performance->measure('deck.serialize', fn () => $deck->toArray(true));
        $payload = $performance->measure('deck.localize', fn () => $this->localizeDeckPayload($payload, $user, $localization));

        return $this->json(['deck' => $payload]);
    }

    #[Route('/decks/{id}', methods: ['GET'])]
    public function show(string $id, #[CurrentUser] User $user, EntityManagerInterface $entityManager, CardLocalizationService $localization): JsonResponse
    {
        $deck = $this->ownedDeck($id, $user, $entityManager);
        if (!$deck) {
            return $this->fail('Deck not found.', 404);
        }

        $this->preloadDeckCards($deck, $entityManager);

        return $this->json(['deck' => $this->localizeDeckPayload($deck->toArray(true), $user, $localization)]);
    }

    #[Route('/decks/{id}/analysis', methods: ['GET'])]
    public function analysis(
        string $id,
        Request $request,
        #[CurrentUser] User $user,
        EntityManagerInterface $entityManager,
        DeckAnalysisService $analysis,
        DeckAnalysisSnapshotService $snapshotService,
        DeckBracketSignalProvider $bracketSignalProvider,
    ): JsonResponse
    {
        $deck = $this->ownedDeck($id, $user, $entityManager);
        if (!$deck) {
            return $this->fail('Deck not found.', 404);
        }

        if ($this->isBracketOnlyAnalysisRequest($request)) {
            return $this->json($snapshotService->bracket($deck, $bracketSignalProvider));
        }

        return $this->json($snapshotService->analyze($deck, $analysis, [
            'includeCommanderInAnalysis' => $request->query->get('includeCommanderInAnalysis'),
            'includeSideboard' => $request->query->get('includeSideboard'),
            'includeMaybeboard' => $request->query->get('includeMaybeboard'),
            'curvePlayabilityMode' => $request->query->get('curvePlayabilityMode'),
            'manaSourcesMode' => $request->query->get('manaSourcesMode'),
        ]));
    }

    private function isBracketOnlyAnalysisRequest(Request $request): bool
    {
        return $request->query->get('view') === 'bracket' || $request->query->get('fields') === 'bracket';
    }

    #[Route('/decks/{id}/analysis/advanced', methods: ['GET'])]
    public function advancedAnalysis(
        string $id,
        #[CurrentUser] User $user,
        EntityManagerInterface $entityManager,
        DeckAdvancedAnalysisSnapshotService $snapshotService,
        DeckAdvancedAnalyzerService $analyzer,
        DeckAdvancedAnalysisImageLocalizer $imageLocalizer,
    ): JsonResponse
    {
        $deck = $this->ownedDeck($id, $user, $entityManager);
        if (!$deck) {
            return $this->fail('Deck not found.', 404);
        }

        return $this->json($imageLocalizer->localize(
            $snapshotService->analyze($deck, $analyzer),
            $user->cardLanguage(),
        ));
    }

    #[Route('/decks/{id}/sections', methods: ['GET'])]
    public function sections(string $id, #[CurrentUser] User $user, EntityManagerInterface $entityManager, CardLocalizationService $localization, DeckDerivedTokenResolver $derivedTokenResolver, RequestPerformanceContext $performance): JsonResponse
    {
        $deck = $performance->measure('deck.sections.load', fn () => $this->ownedDeck($id, $user, $entityManager));
        if (!$deck) {
            return $this->fail('Deck not found.', 404);
        }

        $sections = [
            DeckCard::SECTION_COMMANDER => [],
            DeckCard::SECTION_MAIN => [],
            DeckCard::SECTION_SIDEBOARD => [],
            DeckCard::SECTION_MAYBEBOARD => [],
            'tokens' => [],
        ];
        $counts = [
            DeckCard::SECTION_COMMANDER => 0,
            DeckCard::SECTION_MAIN => 0,
            DeckCard::SECTION_SIDEBOARD => 0,
            DeckCard::SECTION_MAYBEBOARD => 0,
            'tokens' => 0,
            'playableTotal' => 0,
        ];

        $performance->measure('deck.sections.cards', function () use ($deck, $entityManager, &$sections, &$counts): void {
            $this->preloadDeckCards($deck, $entityManager);
            foreach ($deck->cards() as $deckCard) {
                if (!$deckCard instanceof DeckCard) {
                    continue;
                }

                $sections[$deckCard->section()][] = $deckCard->toArray();
                $counts[$deckCard->section()] += $deckCard->quantity();
                if ($deckCard->isPlayable()) {
                    $counts['playableTotal'] += $deckCard->quantity();
                }
            }
        });

        $tokenPayload = $performance->measure('deck.sections.tokens', fn () => $derivedTokenResolver->resolve($deck));
        $sections['tokens'] = $tokenPayload['data'];
        $counts['tokens'] = count($tokenPayload['data']);
        $sections = $performance->measure('deck.sections.localization', fn () => $this->localizeSectionsPayload($sections, $user, $localization));

        return $performance->measure('deck.sections.response', fn () => $this->json([
            'deckId' => $deck->id(),
            'sections' => $sections,
            'counts' => $counts,
        ]));
    }

    #[Route('/decks/{id}/tokens', methods: ['GET'])]
    public function tokens(string $id, #[CurrentUser] User $user, CardLocalizationService $localization, DeckDerivedTokenResolver $derivedTokenResolver): JsonResponse
    {
        $payload = $derivedTokenResolver->resolveForOwnedDeck($id, $user->id());
        if ($payload === null) {
            return $this->fail('Deck not found.', 404);
        }

        return $this->json([
            'deckId' => $id,
            ...$this->localizeTokensPayload($payload, $user, $localization),
        ]);
    }

    #[Route('/decks/{id}/tokens/editor', methods: ['GET'])]
    public function editorTokens(
        string $id,
        #[CurrentUser] User $user,
        EntityManagerInterface $entityManager,
        CardLocalizationService $localization,
        DeckDerivedTokenResolver $derivedTokenResolver,
        DeckEditorTokenSnapshotService $snapshotService,
    ): JsonResponse {
        $deck = $this->ownedDeck($id, $user, $entityManager);
        if (!$deck) {
            return $this->fail('Deck not found.', 404);
        }

        $cardLanguage = LanguageCatalog::normalize($user->cardLanguage()) ?? LanguageCatalog::DEFAULT_LANGUAGE;
        $result = $snapshotService->tokens(
            $deck,
            $cardLanguage,
            $derivedTokenResolver->tokenDataVersion($deck),
            function () use ($deck, $user, $localization, $derivedTokenResolver): array {
                $payload = $derivedTokenResolver->resolveEditor($deck);
                $localizedPayload = $this->localizeTokensPayload($payload, $user, $localization);

                return [
                    'deckId' => $deck->id(),
                    ...$derivedTokenResolver->compactEditorPayload($localizedPayload),
                ];
            },
        );

        return $this->json($result);
    }

    #[Route('/decks/{id}', methods: ['PATCH'])]
    public function update(string $id, Request $request, #[CurrentUser] User $user, EntityManagerInterface $entityManager, CardLocalizationService $localization): JsonResponse
    {
        $deck = $this->ownedDeck($id, $user, $entityManager);
        if (!$deck) {
            return $this->fail('Deck not found.', 404);
        }

        $payload = $this->payload($request);
        if (isset($payload['name'])) {
            $name = trim((string) $payload['name']);
            $nameError = $this->deckNameError($name);
            if ($nameError !== null) {
                return $this->fail($nameError);
            }
            $deck->rename($name);
        }
        if (array_key_exists('format', $payload)) {
            $deckFormat = $this->deckFormatFromPayload($payload);
            if ($deckFormat === false) {
                return $this->fail('Deck format is invalid.');
            }
            $deck->setFormat($deckFormat);
        }
        if (array_key_exists('folderId', $payload)) {
            $folder = $this->folderFromPayload($payload, $user, $entityManager);
            if ($folder === false) {
                return $this->fail('Folder not found.', 404);
            }
            $deck->moveToFolder($folder);
        }
        if (isset($payload['visibility'])) {
            $deck->setVisibility((string) $payload['visibility']);
        }
        $visualsError = $this->applyDeckVisualsPayload($deck, $payload);
        if ($visualsError !== null) {
            return $this->fail($visualsError);
        }

        $entityManager->flush();

        return $this->json(['deck' => $this->localizeDeckPayload($deck->toArray(true), $user, $localization)]);
    }

    #[Route('/decks/{id}', methods: ['DELETE'])]
    public function delete(string $id, #[CurrentUser] User $user, EntityManagerInterface $entityManager): JsonResponse
    {
        $deck = $this->ownedDeck($id, $user, $entityManager);
        if (!$deck) {
            return $this->fail('Deck not found.', 404);
        }

        $activeRoomPlayer = $entityManager->getRepository(RoomPlayer::class)->findOneBy(['deck' => $deck]);
        if ($activeRoomPlayer instanceof RoomPlayer) {
            return $this->fail('This deck cannot be deleted because it is being used in a game.', 409, [
                'code' => 'deck.in_use',
            ]);
        }

        $entityManager->remove($deck);
        $entityManager->flush();

        return $this->json(null, 204);
    }

    #[Route('/decks/{id}/import', methods: ['POST'])]
    public function import(string $id, Request $request, #[CurrentUser] User $user, EntityManagerInterface $entityManager, DecklistParser $parser, DecklistPreviewer $previewer, CardResolver $cardResolver, DeckValidator $validator, CardLocalizationService $localization): JsonResponse
    {
        $deck = $this->ownedDeck($id, $user, $entityManager);
        if (!$deck) {
            return $this->fail('Deck not found.', 404);
        }

        $payload = $this->payload($request);
        $decklist = (string) ($payload['decklist'] ?? '');
        $decklistFormat = $parser->resolveFormat($payload['format'] ?? null, $decklist);
        if ($decklistFormat === null) {
            return $this->fail('Decklist format is invalid.');
        }

        $entries = $parser->parse($decklist, $decklistFormat);
        if ($entries === []) {
            return $this->fail('Decklist is empty or invalid.');
        }

        $selectedCommanders = $this->commandersFromPayload($payload, $cardResolver);
        if ($selectedCommanders === false) {
            return $this->fail('Commander card not found.', 404);
        }
        if (count($selectedCommanders) > 2) {
            return $this->fail('Commander decks can use at most two commanders.');
        }

        $preview = $previewer->preview(
            $entries,
            $decklistFormat,
            $user->cardLanguage(),
            $deck->format(),
            $selectedCommanders === [],
        );
        $commanderConflicts = $this->explicitCommanderSelectionConflicts($preview['entries'], $selectedCommanders);
        if ($commanderConflicts !== []) {
            return $this->fail(sprintf(
                'Selected commanders do not match the decklist commander section: %s. Update the selection or the decklist and import again.',
                implode(', ', $commanderConflicts),
            ));
        }

        $deck->clearCards();
        $selectedCommanderImported = [];
        $hasExplicitCommanders = $selectedCommanders !== [];

        foreach ($preview['entries'] as $entry) {
            $card = $entry['card'];
            if (!$card instanceof Card) {
                continue;
            }

            $quantity = (int) $entry['quantity'];
            $section = (string) $entry['section'];
            $matchedCommander = $this->matchingSelectedCommander($card, $selectedCommanders);
            if ($matchedCommander instanceof Card && !isset($selectedCommanderImported[$matchedCommander->scryfallId()])) {
                $deck->addOrIncrementCard($matchedCommander, 1, DeckCard::SECTION_COMMANDER);
                $selectedCommanderImported[$matchedCommander->scryfallId()] = true;

                $remainingQuantity = max(0, $quantity - 1);
                if ($remainingQuantity > 0 && $section !== DeckCard::SECTION_COMMANDER) {
                    $deck->addOrIncrementCard($card, $remainingQuantity, $section);
                }
                continue;
            }

            if ($hasExplicitCommanders && $section === DeckCard::SECTION_COMMANDER) {
                continue;
            }

            $deck->addOrIncrementCard($card, $quantity, $section);
        }

        foreach ($selectedCommanders as $selectedCommander) {
            if (!isset($selectedCommanderImported[$selectedCommander->scryfallId()])) {
                $deck->addOrIncrementCard($selectedCommander, 1, DeckCard::SECTION_COMMANDER);
            }
        }

        $validation = $validator->validate($deck);
        $deck->markValidationResult(($validation['valid'] ?? false) === true);
        $entityManager->flush();
        $missingQuantity = array_reduce(
            $preview['missingCards'],
            static fn (int $total, array $missingCard): int => $total + max(1, (int) ($missingCard['quantity'] ?? 1)),
            0,
        );
        $summary = $this->importSummary($deck, $decklistFormat, count($entries), $missingQuantity);

        return $this->json([
            'format' => $decklistFormat,
            'deck' => $this->localizeDeckPayload($deck->toArray(true), $user, $localization),
            'missing' => $this->missingNames($preview['missingCards']),
            'summary' => $summary,
            'missingCards' => $preview['missingCards'],
        ]);
    }

    #[Route('/decks/{id}/export', methods: ['GET'])]
    public function export(string $id, Request $request, #[CurrentUser] User $user, EntityManagerInterface $entityManager, DecklistParser $parser, DecklistExporter $exporter): JsonResponse
    {
        $deck = $this->ownedDeck($id, $user, $entityManager);
        if (!$deck) {
            return $this->fail('Deck not found.', 404);
        }

        $format = $parser->normalizeFormat($request->query->get('format'));
        if ($format === null) {
            return $this->fail('Decklist format is invalid.');
        }

        return $this->json($exporter->export($deck, $format));
    }

    #[Route('/decks/{id}/cards', methods: ['POST'])]
    public function addCard(string $id, Request $request, #[CurrentUser] User $user, EntityManagerInterface $entityManager, CardResolver $cardResolver, CardLocalizationService $localization): JsonResponse
    {
        $deck = $this->ownedDeck($id, $user, $entityManager);
        if (!$deck) {
            return $this->fail('Deck not found.', 404);
        }

        $payload = $this->payload($request);
        $section = (string) ($payload['section'] ?? DeckCard::SECTION_MAIN);
        if (!$this->isValidSection($section)) {
            return $this->fail('section must be commander, main, sideboard, or maybeboard.');
        }

        $resolved = $cardResolver->resolveUnique($payload);
        $card = $resolved['card'];
        if (!$card instanceof Card) {
            if ($resolved['error'] === 'ambiguous') {
                return $this->fail('Card resolution is ambiguous.', 409, [
                    'matches' => array_map(static fn (Card $card): array => $card->toArray(), $resolved['matches']),
                ]);
            }

            return $this->fail('Card not found.', 404);
        }

        $deck->addOrIncrementCard($card, (int) ($payload['quantity'] ?? 1), $section);
        $entityManager->flush();

        return $this->json(['deck' => $this->localizeDeckPayload($deck->toArray(true), $user, $localization)], 201);
    }

    #[Route('/decks/{id}/cards', methods: ['PATCH'])]
    public function updateCards(string $id, Request $request, #[CurrentUser] User $user, EntityManagerInterface $entityManager, CardLocalizationService $localization): JsonResponse
    {
        $deck = $this->ownedDeck($id, $user, $entityManager);
        if (!$deck) {
            return $this->fail('Deck not found.', 404);
        }

        $cards = $this->payload($request)['cards'] ?? null;
        if (!is_array($cards)) {
            return $this->fail('cards must be an array.');
        }

        foreach ($cards as $payload) {
            if (!is_array($payload)) {
                continue;
            }

            $deckCard = $this->deckCard($deck, (string) ($payload['deckCardId'] ?? ''));
            if (!$deckCard) {
                return $this->fail('Deck card not found.', 404);
            }

            if (array_key_exists('quantity', $payload) && (int) $payload['quantity'] <= 0) {
                $deck->removeCard($deckCard);
                $entityManager->remove($deckCard);
                continue;
            }

            if (isset($payload['quantity'])) {
                $deckCard->changeQuantity((int) $payload['quantity']);
            }

            if (isset($payload['section'])) {
                $section = (string) $payload['section'];
                if (!$this->isValidSection($section)) {
                    return $this->fail('section must be commander, main, sideboard, or maybeboard.');
                }

                $merged = $deck->moveOrMergeCard($deckCard, $section);
                if ($merged !== $deckCard) {
                    $entityManager->remove($deckCard);
                }
            }
        }

        $deck->markDecklistChanged();
        $entityManager->flush();

        return $this->json(['deck' => $this->localizeDeckPayload($deck->toArray(true), $user, $localization)]);
    }

    #[Route('/decks/{id}/commanders', methods: ['PUT'])]
    public function replaceCommanders(string $id, Request $request, #[CurrentUser] User $user, EntityManagerInterface $entityManager, CardResolver $cardResolver, CardLocalizationService $localization): JsonResponse
    {
        $deck = $this->ownedDeck($id, $user, $entityManager);
        if (!$deck) {
            return $this->fail('Deck not found.', 404);
        }

        $cards = $this->payload($request)['cards'] ?? null;
        if (!is_array($cards)) {
            return $this->fail('cards must be an array.');
        }
        if (count($cards) > 2) {
            return $this->fail('Commander decks can use at most two commanders.');
        }

        $desiredCards = [];
        foreach ($cards as $payload) {
            if (!is_array($payload)) {
                continue;
            }

            $source = $this->deckCard($deck, (string) ($payload['deckCardId'] ?? ''));
            if ($source instanceof DeckCard) {
                $card = $source->card();
            } else {
                $resolved = $cardResolver->resolveUnique($payload);
                $card = $resolved['card'];
                if (!$card instanceof Card) {
                    if ($resolved['error'] === 'ambiguous') {
                        return $this->fail('Card resolution is ambiguous.', 409, [
                            'matches' => array_map(static fn (Card $card): array => $card->toArray(), $resolved['matches']),
                        ]);
                    }

                    return $this->fail('Card not found.', 404);
                }
            }

            $desiredCards[$card->scryfallId()] = $card;
        }

        if (count($desiredCards) > 2) {
            return $this->fail('Commander decks can use at most two commanders.');
        }

        foreach ($this->deckCardsBySection($deck, DeckCard::SECTION_COMMANDER) as $commander) {
            if (isset($desiredCards[$commander->card()->scryfallId()])) {
                $commander->changeQuantity(1);
                continue;
            }

            $deck->addOrIncrementCard($commander->card(), $commander->quantity(), DeckCard::SECTION_MAIN);
            $deck->removeCard($commander);
            $entityManager->remove($commander);
        }

        foreach ($desiredCards as $card) {
            if ($deck->findCardEntry($card, DeckCard::SECTION_COMMANDER) instanceof DeckCard) {
                continue;
            }

            $mainEntry = $deck->findCardEntry($card, DeckCard::SECTION_MAIN);
            if ($mainEntry instanceof DeckCard) {
                if ($mainEntry->quantity() > 1) {
                    $mainEntry->changeQuantity($mainEntry->quantity() - 1);
                    $deck->addOrIncrementCard($card, 1, DeckCard::SECTION_COMMANDER);
                } else {
                    $mainEntry->moveToSection(DeckCard::SECTION_COMMANDER);
                }
                continue;
            }

            $deck->addOrIncrementCard($card, 1, DeckCard::SECTION_COMMANDER);
        }

        $deck->markDecklistChanged();
        $entityManager->flush();

        return $this->json(['deck' => $this->localizeDeckPayload($deck->toArray(true), $user, $localization)]);
    }

    #[Route('/decks/{id}/cards/{deckCardId}', methods: ['PATCH'])]
    public function updateCard(string $id, string $deckCardId, Request $request, #[CurrentUser] User $user, EntityManagerInterface $entityManager, CardLocalizationService $localization): JsonResponse
    {
        $deck = $this->ownedDeck($id, $user, $entityManager);
        if (!$deck) {
            return $this->fail('Deck not found.', 404);
        }

        $deckCard = $this->deckCard($deck, $deckCardId);
        if (!$deckCard) {
            return $this->fail('Deck card not found.', 404);
        }

        $payload = $this->payload($request);
        if (isset($payload['quantity'])) {
            $deckCard->changeQuantity((int) $payload['quantity']);
        }
        if (isset($payload['section'])) {
            $section = (string) $payload['section'];
            if (!$this->isValidSection($section)) {
                return $this->fail('section must be commander, main, sideboard, or maybeboard.');
            }
            $merged = $deck->moveOrMergeCard($deckCard, $section);
            if ($merged !== $deckCard) {
                $entityManager->remove($deckCard);
            }
        }
        $deck->markDecklistChanged();
        $entityManager->flush();

        return $this->json(['deck' => $this->localizeDeckPayload($deck->toArray(true), $user, $localization)]);
    }

    #[Route('/decks/{id}/cards/{deckCardId}/printings', methods: ['GET'])]
    public function cardPrintings(string $id, string $deckCardId, #[CurrentUser] User $user, EntityManagerInterface $entityManager, CardPrintVersionProvider $printVersions): JsonResponse
    {
        $deck = $this->ownedDeck($id, $user, $entityManager);
        if (!$deck) {
            return $this->fail('Deck not found.', 404);
        }

        $deckCard = $this->deckCard($deck, $deckCardId);
        if (!$deckCard) {
            return $this->fail('Deck card not found.', 404);
        }

        return $this->json([
            'deckCardId' => $deckCard->id(),
            'data' => array_map(
                static fn (Card $card): array => $card->toArray(),
                $printVersions->printVersionCards($deckCard->card(), $entityManager, $user->cardLanguage()),
            ),
        ]);
    }

    #[Route('/decks/{id}/cards/{deckCardId}/printing', methods: ['PATCH'])]
    public function selectCardPrinting(string $id, string $deckCardId, Request $request, #[CurrentUser] User $user, EntityManagerInterface $entityManager, CardLocalizationService $localization, CardPrintVersionProvider $printVersions): JsonResponse
    {
        $deck = $this->ownedDeck($id, $user, $entityManager);
        if (!$deck) {
            return $this->fail('Deck not found.', 404);
        }

        $deckCard = $this->deckCard($deck, $deckCardId);
        if (!$deckCard) {
            return $this->fail('Deck card not found.', 404);
        }

        $payload = $this->payload($request);
        $scryfallId = trim((string) ($payload['scryfallId'] ?? ''));
        if ($scryfallId === '') {
            return $this->fail('scryfallId is required.');
        }

        $targetCard = $entityManager->getRepository(Card::class)->findOneBy(['scryfallId' => $scryfallId]);
        if (!$targetCard instanceof Card) {
            return $this->fail('Print version not found.', 404);
        }
        if (!$printVersions->isEquivalentPrintVersion($deckCard->card(), $targetCard)) {
            return $this->fail('Selected print version does not match this card.', 422);
        }

        $selectedEntry = $deck->replaceEquivalentCardPrint($deckCard, $targetCard);
        if ($selectedEntry !== $deckCard) {
            $entityManager->remove($deckCard);
        }

        $entityManager->flush();

        return $this->json(['deck' => $this->localizeDeckPayload($deck->toArray(true), $user, $localization)]);
    }

    #[Route('/decks/{id}/cards/{deckCardId}', methods: ['DELETE'])]
    public function deleteCard(string $id, string $deckCardId, #[CurrentUser] User $user, EntityManagerInterface $entityManager, CardLocalizationService $localization): JsonResponse
    {
        $deck = $this->ownedDeck($id, $user, $entityManager);
        if (!$deck) {
            return $this->fail('Deck not found.', 404);
        }

        $deckCard = $this->deckCard($deck, $deckCardId);
        if (!$deckCard) {
            return $this->fail('Deck card not found.', 404);
        }

        $deck->removeCard($deckCard);
        $entityManager->remove($deckCard);
        $entityManager->flush();

        return $this->json(['deck' => $this->localizeDeckPayload($deck->toArray(true), $user, $localization)]);
    }

    #[Route('/decks/{id}/validate-commander', methods: ['POST'])]
    public function validateCommander(string $id, #[CurrentUser] User $user, EntityManagerInterface $entityManager, DeckValidator $validator): JsonResponse
    {
        $deck = $this->ownedDeck($id, $user, $entityManager);
        if (!$deck) {
            return $this->fail('Deck not found.', 404);
        }

        $validation = $validator->validate($deck);
        $deck->markValidationResult(($validation['valid'] ?? false) === true);
        $entityManager->flush();

        return $this->json($validation);
    }

    private function preloadDeckCards(Deck $deck, EntityManagerInterface $entityManager): void
    {
        // Fetch the collection and its cards together before serialization.
        // Doctrine initializes the existing managed deck's collection in this read.
        $entityManager->createQueryBuilder()
            ->select('deck', 'line', 'card')
            ->from(Deck::class, 'deck')
            ->leftJoin('deck.cards', 'line')
            ->leftJoin('line.card', 'card')
            ->where('deck.id = :deck')
            ->setParameter('deck', $deck->id())
            ->getQuery()
            ->getResult();
    }

    private function ownedDeck(string $id, User $user, EntityManagerInterface $entityManager): ?Deck
    {
        $deck = $entityManager->getRepository(Deck::class)->find($id);

        return $deck instanceof Deck && $deck->owner()->id() === $user->id() ? $deck : null;
    }

    private function ownedDeckBySlug(string $slug, User $user, EntityManagerInterface $entityManager): ?Deck
    {
        $deck = $entityManager->getRepository(Deck::class)->findOneBy(['slug' => $slug]);

        return $deck instanceof Deck && $deck->owner()->id() === $user->id() ? $deck : null;
    }

    private function ensureUniqueSlug(Deck $deck, EntityManagerInterface $entityManager): void
    {
        for ($attempt = 0; $attempt < 5; $attempt++) {
            if ($attempt === 0) {
                $deck->ensureSlug();
            } else {
                $deck->regenerateSlug();
            }

            $slug = $deck->slug();
            if ($slug === null || $slug === '') {
                continue;
            }

            $existing = $entityManager->getRepository(Deck::class)->findOneBy(['slug' => $slug]);
            if (!$existing instanceof Deck || $existing->id() === $deck->id()) {
                return;
            }
        }

        throw new \RuntimeException('Could not generate a unique deck slug.');
    }

    private function ownedFolder(string $id, User $user, EntityManagerInterface $entityManager): ?DeckFolder
    {
        $folder = $entityManager->getRepository(DeckFolder::class)->find($id);

        return $folder instanceof DeckFolder && $folder->owner()->id() === $user->id() ? $folder : null;
    }

    /**
     * @return DeckFolder|false|null
     */
    private function folderFromPayload(array $payload, User $user, EntityManagerInterface $entityManager): DeckFolder|false|null
    {
        if (!array_key_exists('folderId', $payload) || $payload['folderId'] === null || $payload['folderId'] === '') {
            return null;
        }

        return $this->ownedFolder((string) $payload['folderId'], $user, $entityManager) ?? false;
    }

    private function deckCard(Deck $deck, string $deckCardId): ?DeckCard
    {
        foreach ($deck->cards() as $deckCard) {
            if ($deckCard instanceof DeckCard && $deckCard->id() === $deckCardId) {
                return $deckCard;
            }
        }

        return null;
    }

    private function isValidSection(string $section): bool
    {
        return in_array($section, DeckCard::SECTIONS, true);
    }

    private function visibilityFromPayload(array $payload): string
    {
        return in_array(($payload['visibility'] ?? null), [Deck::VISIBILITY_PRIVATE, Deck::VISIBILITY_PUBLIC], true)
            ? (string) $payload['visibility']
            : Deck::VISIBILITY_PRIVATE;
    }

    /**
     * @param array<string,mixed> $payload
     */
    private function applyDeckVisualsPayload(Deck $deck, array $payload): ?string
    {
        if (array_key_exists('backgroundName', $payload)) {
            $backgroundName = trim((string) $payload['backgroundName']);
            if (!DeckVisualCatalog::isSupportedBackgroundName($backgroundName)) {
                return 'Deck background is invalid.';
            }
            $deck->setBackgroundName($backgroundName);
        }

        if (array_key_exists('sleevesName', $payload)) {
            $sleevesName = trim((string) $payload['sleevesName']);
            if (!DeckVisualCatalog::isSupportedSleevesName($sleevesName)) {
                return 'Deck sleeves are invalid.';
            }
            $deck->setSleevesName($sleevesName);
        }

        return null;
    }

    private function deckNameError(string $name): ?string
    {
        if ($name === '') {
            return 'Deck name is required.';
        }
        if (mb_strlen($name) > self::MAX_DECK_NAME_LENGTH) {
            return sprintf('Deck name must be %d characters or fewer.', self::MAX_DECK_NAME_LENGTH);
        }

        return null;
    }

    /**
     * @return Card|false|null
     */
    private function commandersFromPayload(array $payload, CardResolver $cardResolver): array|false
    {
        $commanderPayloads = $payload['commanders'] ?? null;
        if (!is_array($commanderPayloads)) {
            $commanderScryfallIds = $payload['commanderScryfallIds'] ?? null;
            if (is_array($commanderScryfallIds)) {
                $commanderPayloads = array_values(array_filter(
                    array_map(
                        static fn (mixed $scryfallId): ?array => is_string($scryfallId) && trim($scryfallId) !== ''
                            ? ['scryfallId' => trim($scryfallId)]
                            : null,
                        $commanderScryfallIds,
                    ),
                    static fn (mixed $commanderPayload): bool => is_array($commanderPayload),
                ));
            }
        }
        if (!is_array($commanderPayloads)) {
            $commanderPayload = $payload['commander'] ?? null;
            if ($commanderPayload === null) {
                $scryfallId = trim((string) ($payload['commanderScryfallId'] ?? ''));
                $commanderPayload = $scryfallId !== '' ? ['scryfallId' => $scryfallId] : null;
            }
            $commanderPayloads = is_array($commanderPayload) ? [$commanderPayload] : [];
        }

        $resolvedCommanders = [];
        foreach ($commanderPayloads as $commanderPayload) {
            if (!is_array($commanderPayload)) {
                continue;
            }

            $resolved = $cardResolver->resolveUnique($commanderPayload);
            if (!$resolved['card'] instanceof Card) {
                return false;
            }

            $resolvedCommanders[$resolved['card']->scryfallId()] = $resolved['card'];
        }

        return array_values($resolvedCommanders);
    }

    /**
     * @return array<string,int|string>
     */
    private function importSummary(Deck $deck, string $format, int $parsedCards, int $missingCards): array
    {
        $counts = [
            DeckCard::SECTION_COMMANDER => 0,
            DeckCard::SECTION_MAIN => 0,
            DeckCard::SECTION_SIDEBOARD => 0,
            DeckCard::SECTION_MAYBEBOARD => 0,
        ];
        $importedCards = 0;

        foreach ($deck->cards() as $deckCard) {
            if (!$deckCard instanceof DeckCard) {
                continue;
            }

            $quantity = $deckCard->quantity();
            $counts[$deckCard->section()] = ($counts[$deckCard->section()] ?? 0) + $quantity;
            $importedCards += $quantity;
        }

        return [
            'format' => $format,
            'parsedCards' => $parsedCards,
            'totalCards' => $importedCards + $missingCards,
            'resolvedCards' => $importedCards,
            'importedCards' => $importedCards,
            'missingCards' => $missingCards,
            'commanderCount' => $counts[DeckCard::SECTION_COMMANDER],
            'mainCount' => $counts[DeckCard::SECTION_MAIN],
            'sideboardCount' => $counts[DeckCard::SECTION_SIDEBOARD],
            'maybeboardCount' => $counts[DeckCard::SECTION_MAYBEBOARD],
            'playableTotal' => $counts[DeckCard::SECTION_COMMANDER] + $counts[DeckCard::SECTION_MAIN],
        ];
    }

    private function isSameCommanderCard(Card $importedCard, Card $selectedCommander): bool
    {
        return $importedCard->scryfallId() === $selectedCommander->scryfallId()
            || $this->isEquivalentPrintVersion($importedCard, $selectedCommander)
            || count(array_intersect($this->cardNameIdentities($importedCard), $this->cardNameIdentities($selectedCommander))) > 0;
    }

    private function deckFormatFromPayload(array $payload): string|false
    {
        if (!array_key_exists('format', $payload)) {
            return DeckFormatCatalog::defaultId();
        }

        $format = DeckFormatCatalog::normalize($payload['format']);

        return $format ?? false;
    }

    /**
     * @param list<Card> $selectedCommanders
     */
    private function matchingSelectedCommander(Card $importedCard, array $selectedCommanders): ?Card
    {
        foreach ($selectedCommanders as $selectedCommander) {
            if ($this->isSameCommanderCard($importedCard, $selectedCommander)) {
                return $selectedCommander;
            }
        }

        return null;
    }

    /**
     * @param array<int, array{section:string,name:string,card:?Card}> $entries
     * @param list<Card> $selectedCommanders
     * @return list<string>
     */
    private function explicitCommanderSelectionConflicts(array $entries, array $selectedCommanders): array
    {
        if ($selectedCommanders === []) {
            return [];
        }

        $conflicts = [];
        foreach ($entries as $entry) {
            if (($entry['section'] ?? null) !== DeckCard::SECTION_COMMANDER) {
                continue;
            }

            $card = $entry['card'] ?? null;
            if (!$card instanceof Card || $this->matchingSelectedCommander($card, $selectedCommanders) instanceof Card) {
                continue;
            }

            $conflicts[$card->scryfallId()] = $entry['name'];
        }

        return array_values($conflicts);
    }

    /**
     * @return list<Card>
     */
    private function printVersionCards(Card $card, EntityManagerInterface $entityManager, ?string $preferredLanguage = null): array
    {
        $preferredLanguage = LanguageCatalog::normalize($preferredLanguage);
        $candidates = $entityManager->getRepository(Card::class)
            ->createQueryBuilder('card')
            ->andWhere('card.normalizedName IN (:names)')
            ->setParameter('names', [$card->normalizedName()])
            ->orderBy('card.setCode', 'ASC')
            ->addOrderBy('card.collectorNumber', 'ASC')
            ->getQuery()
            ->getResult();

        $cards = array_values(array_filter(
            $candidates,
            fn (Card $candidate): bool => $this->isEquivalentPrintVersion($card, $candidate),
        ));
        $cards = $this->cardsInPrintVersionLanguage($cards, $preferredLanguage ?? LanguageCatalog::DEFAULT_LANGUAGE);

        usort($cards, static function (Card $left, Card $right): int {
            return [$left->name(), $left->setCode() ?? '', $left->collectorNumber() ?? '']
                <=> [$right->name(), $right->setCode() ?? '', $right->collectorNumber() ?? ''];
        });

        return $cards;
    }

    /**
     * @param list<Card> $cards
     *
     * @return list<Card>
     */
    private function cardsInPrintVersionLanguage(array $cards, string $preferredLanguage): array
    {
        $commonPrintCards = $this->filterCardsByPrintLanguages($cards, LanguageCatalog::commonPrintLanguages());
        $preferredCards = $this->filterCardsByPrintLanguage($cards, $preferredLanguage);
        if ($preferredCards !== []) {
            return $this->uniqueCardsByScryfallId([...$preferredCards, ...$commonPrintCards]);
        }

        if ($preferredLanguage === LanguageCatalog::DEFAULT_LANGUAGE) {
            return $commonPrintCards;
        }

        return $this->uniqueCardsByScryfallId([
            ...$this->filterCardsByPrintLanguage($cards, LanguageCatalog::DEFAULT_LANGUAGE),
            ...$commonPrintCards,
        ]);
    }

    /**
     * @param list<Card> $cards
     *
     * @return list<Card>
     */
    private function filterCardsByPrintLanguage(array $cards, string $language): array
    {
        return array_values(array_filter(
            $cards,
            fn (Card $card): bool => (LanguageCatalog::normalize($card->lang()) ?? LanguageCatalog::DEFAULT_LANGUAGE) === $language
                && $this->isPrintVersionImageAvailable($card),
        ));
    }

    /**
     * @param list<Card> $cards
     * @param list<string> $languages
     *
     * @return list<Card>
     */
    private function filterCardsByPrintLanguages(array $cards, array $languages): array
    {
        $languagesByCode = array_fill_keys($languages, true);

        return array_values(array_filter(
            $cards,
            fn (Card $card): bool => isset($languagesByCode[LanguageCatalog::normalize($card->lang()) ?? LanguageCatalog::DEFAULT_LANGUAGE])
                && $this->isPrintVersionImageAvailable($card),
        ));
    }

    /**
     * @param list<Card> $cards
     *
     * @return list<Card>
     */
    private function uniqueCardsByScryfallId(array $cards): array
    {
        $uniqueCards = [];
        foreach ($cards as $card) {
            $uniqueCards[$card->scryfallId()] ??= $card;
        }

        return array_values($uniqueCards);
    }

    private function isPrintVersionImageAvailable(Card $card): bool
    {
        $imageStatus = $card->imageStatus();
        if ($imageStatus === null) {
            return true;
        }

        return !in_array(strtolower(trim($imageStatus)), ['missing', 'placeholder'], true);
    }

    private function isEquivalentPrintVersion(Card $source, Card $candidate): bool
    {
        return $source->normalizedName() === $candidate->normalizedName();
    }

    /**
     * @return list<string>
     */
    private function cardNameIdentities(Card $card): array
    {
        $names = $this->normalizedCardNames($card->name());
        $names = [...$names, ...$this->normalizedCardNames($card->printedName())];
        $names = [...$names, ...$this->normalizedCardNames($card->flavorName())];
        foreach ($card->cardFaces() as $face) {
            $names = [...$names, ...$this->normalizedCardNames($face['name'] ?? null)];
            $names = [...$names, ...$this->normalizedCardNames($face['printed_name'] ?? null)];
            $names = [...$names, ...$this->normalizedCardNames($face['printedName'] ?? null)];
        }

        return array_values(array_filter(array_unique($names)));
    }

    /**
     * @return list<string>
     */
    private function normalizedCardNames(?string $name): array
    {
        if (!is_string($name) || trim($name) === '') {
            return [];
        }

        $names = [Card::normalizeName($name)];
        foreach (explode('//', $name) as $namePart) {
            $names[] = Card::normalizeName($namePart);
        }

        return array_values(array_filter(array_unique($names)));
    }

    /**
     * @return list<DeckCard>
     */
    private function deckCardsBySection(Deck $deck, string $section): array
    {
        $cards = [];
        foreach ($deck->cards() as $deckCard) {
            if ($deckCard instanceof DeckCard && $deckCard->section() === $section) {
                $cards[] = $deckCard;
            }
        }

        return $cards;
    }

    /**
     * @param array<int, array{name:string}> $missingCards
     * @return list<string>
     */
    private function missingNames(array $missingCards): array
    {
        return array_values(array_unique(array_map(static fn (array $card): string => $card['name'], $missingCards)));
    }

    /**
     * @param list<Card> $matches
     * @return array<string,mixed>
     */
    private function missingCardPayload(array $payload, int $line, string $reason, array $matches = []): array
    {
        return [
            'name' => (string) ($payload['name'] ?? $payload['scryfallId'] ?? 'Unknown card'),
            'quantity' => max(1, (int) ($payload['quantity'] ?? 1)),
            'section' => $this->isValidSection((string) ($payload['section'] ?? DeckCard::SECTION_MAIN)) ? (string) ($payload['section'] ?? DeckCard::SECTION_MAIN) : DeckCard::SECTION_MAIN,
            'setCode' => isset($payload['setCode']) ? (string) $payload['setCode'] : null,
            'collectorNumber' => isset($payload['collectorNumber']) ? (string) $payload['collectorNumber'] : null,
            'line' => $line,
            'rawLine' => '',
            'reason' => $reason,
            'matches' => array_map(static fn (Card $card): array => $card->toArray(), $matches),
        ];
    }

    /**
     * @param array<string,mixed> $deckPayload
     *
     * @return array<string,mixed>
     */
    private function localizeDeckPayload(array $deckPayload, User $user, CardLocalizationService $localization): array
    {
        $payloads = [];
        $targets = [];
        if (is_array($deckPayload['commanders'] ?? null)) {
            foreach ($deckPayload['commanders'] as $index => $commanderPayload) {
                if (!is_array($commanderPayload)) {
                    continue;
                }

                $targets[] = ['kind' => 'commander', 'index' => $index];
                $payloads[] = $commanderPayload;
            }
        }

        if (is_array($deckPayload['cards'] ?? null)) {
            foreach ($deckPayload['cards'] as $index => $line) {
                if (!is_array($line) || !is_array($line['card'] ?? null)) {
                    continue;
                }

                $targets[] = ['kind' => 'card', 'index' => $index];
                $payloads[] = $line['card'];
            }
        }

        if ($payloads !== []) {
            $localizedPayloads = $this->localizeDeckCardPayloads($payloads, $user, $localization);
            foreach ($targets as $offset => $target) {
                $localizedPayload = $localizedPayloads[$offset] ?? null;
                if (!is_array($localizedPayload)) {
                    continue;
                }

                if ($target['kind'] === 'commander') {
                    $index = $target['index'] ?? null;
                    if (is_int($index)) {
                        $deckPayload['commanders'][$index] = $localizedPayload;
                    }
                    continue;
                }

                $index = $target['index'] ?? null;
                if (is_int($index) && is_array($deckPayload['cards'][$index] ?? null)) {
                    $deckPayload['cards'][$index]['card'] = $localizedPayload;
                }
            }
        }

        $deckPayload['commanders'] = is_array($deckPayload['commanders'] ?? null)
            ? array_values(array_filter(
                $deckPayload['commanders'],
                static fn (mixed $payload): bool => is_array($payload),
            ))
            : [];

        if (is_array($deckPayload['cards'] ?? null)) {
            $deckPayload['cards'] = array_values($deckPayload['cards']);
        }

        return $deckPayload;
    }

    /**
     * @param mixed $line
     *
     * @return mixed
     */
    private function localizeDeckCardLine(mixed $line, User $user, CardLocalizationService $localization): mixed
    {
        if (!is_array($line) || !is_array($line['card'] ?? null)) {
            return $line;
        }

        $line['card'] = $this->localizeDeckCardPayload($line['card'], $user, $localization);

        return $line;
    }

    /**
     * @param array<string,mixed> $sections
     *
     * @return array<string,mixed>
     */
    private function localizeSectionsPayload(array $sections, User $user, CardLocalizationService $localization): array
    {
        $language = LanguageCatalog::normalize($user->cardLanguage()) ?? LanguageCatalog::DEFAULT_LANGUAGE;
        if ($language !== LanguageCatalog::DEFAULT_LANGUAGE && is_array($sections['tokens'] ?? null)) {
            $tokenSources = $this->localizeTokenSources(
                ['data' => $sections['tokens'], 'unresolved' => []],
                $language,
                $localization,
            );
            $sections['tokens'] = $tokenSources['data'];
        }

        $payloads = [];
        $locations = [];
        foreach ([DeckCard::SECTION_COMMANDER, DeckCard::SECTION_MAIN, DeckCard::SECTION_SIDEBOARD, DeckCard::SECTION_MAYBEBOARD, 'tokens'] as $section) {
            if (!is_array($sections[$section] ?? null)) {
                continue;
            }

            $sections[$section] = array_values($sections[$section]);
            $field = $section === 'tokens' ? 'token' : 'card';
            foreach ($sections[$section] as $index => $entry) {
                if (is_array($entry) && is_array($entry[$field] ?? null)) {
                    $locations[] = [$section, $index, $field];
                    $payloads[] = $entry[$field];
                }
            }
        }

        // One batch also shares canonical English type lookup across all sections.
        $localizedPayloads = $this->localizeDeckCardPayloads($payloads, $user, $localization);
        foreach ($locations as $offset => [$section, $index, $field]) {
            $sections[$section][$index][$field] = $localizedPayloads[$offset] ?? $payloads[$offset];
        }

        return $sections;
    }

    /**
     * @param array{data:list<array<string,mixed>>,unresolved:list<array<string,mixed>>} $payload
     *
     * @return array{data:list<array<string,mixed>>,unresolved:list<array<string,mixed>>}
     */
    private function localizeTokensPayload(array $payload, User $user, CardLocalizationService $localization): array
    {
        $language = LanguageCatalog::normalize($user->cardLanguage()) ?? LanguageCatalog::DEFAULT_LANGUAGE;
        if ($language !== LanguageCatalog::DEFAULT_LANGUAGE) {
            $payload = $this->localizeTokenSources($payload, $language, $localization);
        }

        return [
            'data' => $this->localizeTokensData($payload['data'] ?? [], $user, $localization),
            'unresolved' => $payload['unresolved'] ?? [],
        ];
    }

    /**
     * @param array{data:list<array<string,mixed>>,unresolved:list<array<string,mixed>>} $payload
     * @return array{data:list<array<string,mixed>>,unresolved:list<array<string,mixed>>}
     */
    private function localizeTokenSources(array $payload, string $language, CardLocalizationService $localization): array
    {
        $sourceIds = [];
        foreach (['data', 'unresolved'] as $section) {
            foreach ($payload[$section] as $entry) {
                $id = $entry['sourceCard']['scryfallId'] ?? null;
                if (is_string($id) && $id !== '') {
                    $sourceIds[$id] = true;
                }
            }
        }
        $names = $localization->displayNamesForScryfallIds(array_keys($sourceIds), $language);
        foreach (['data', 'unresolved'] as $section) {
            foreach ($payload[$section] as $index => $entry) {
                $id = $entry['sourceCard']['scryfallId'] ?? null;
                if (is_string($id) && isset($names[$id])) {
                    $payload[$section][$index]['sourceCard']['name'] = $names[$id];
                }
            }
        }

        return $payload;
    }

    /**
     * @param list<array<string,mixed>> $tokens
     *
     * @return list<array<string,mixed>>
     */
    private function localizeTokensData(array $tokens, User $user, CardLocalizationService $localization): array
    {
        $payloads = [];
        $indexes = [];
        foreach ($tokens as $index => $tokenEntry) {
            if (is_array($tokenEntry) && is_array($tokenEntry['token'] ?? null)) {
                $indexes[] = $index;
                $payloads[] = $tokenEntry['token'];
            }
        }

        if ($payloads !== []) {
            $localizedPayloads = $this->localizeDeckCardPayloads($payloads, $user, $localization);
            foreach ($indexes as $offset => $index) {
                if (is_array($localizedPayloads[$offset] ?? null) && is_array($tokens[$index] ?? null)) {
                    $tokens[$index]['token'] = $localizedPayloads[$offset];
                }
            }
        }

        return array_values($tokens);
    }

    /**
     * Keep deck card type lines canonical so frontend grouping logic remains language-agnostic.
     *
     * @param array<string,mixed> $payload
     *
     * @return array<string,mixed>
     */
    private function localizeDeckCardPayload(array $payload, User $user, CardLocalizationService $localization): array
    {
        return $this->localizeDeckCardPayloads([$payload], $user, $localization)[0] ?? $payload;
    }

    /**
     * @param list<array<string,mixed>> $payloads
     *
     * @return list<array<string,mixed>>
     */
    private function localizeDeckCardPayloads(array $payloads, User $user, CardLocalizationService $localization): array
    {
        if ($payloads === []) {
            return [];
        }

        return $localization->withCandidateCache(function () use ($payloads, $user, $localization): array {
            $localizedPayloads = $localization->localizeCardPayloads($payloads, $user->cardLanguage(), true);
            $canonicalTypeLinesByScryfallId = $this->canonicalDeckTypeLinesByScryfallId($payloads, $localization);

            return array_values(array_map(
                fn (array $payload, int $index): array => $this->preserveCanonicalDeckTypeLines(
                    $payload,
                    is_array($localizedPayloads[$index] ?? null) ? $localizedPayloads[$index] : $payload,
                    $canonicalTypeLinesByScryfallId,
                ),
                $payloads,
                array_keys($payloads),
            ));
        });
    }

    /**
     * @param array<string,mixed> $sourcePayload
     * @param array<string,mixed> $localizedPayload
     * @param array<string,array<string,mixed>> $canonicalTypeLinesByScryfallId
     *
     * @return array<string,mixed>
     */
    private function preserveCanonicalDeckTypeLines(
        array $sourcePayload,
        array $localizedPayload,
        array $canonicalTypeLinesByScryfallId = [],
    ): array
    {
        $scryfallId = trim((string) ($sourcePayload['scryfallId'] ?? ''));
        $canonicalPayload = $scryfallId !== '' ? ($canonicalTypeLinesByScryfallId[$scryfallId] ?? null) : null;

        if (is_array($canonicalPayload) && array_key_exists('typeLine', $canonicalPayload)) {
            $localizedPayload['typeLine'] = $canonicalPayload['typeLine'];
        } elseif (array_key_exists('typeLine', $sourcePayload)) {
            $localizedPayload['typeLine'] = $sourcePayload['typeLine'];
        }

        $canonicalFaces = is_array($canonicalPayload['cardFaces'] ?? null) ? $canonicalPayload['cardFaces'] : null;
        $sourceFaces = is_array($sourcePayload['cardFaces'] ?? null) ? $sourcePayload['cardFaces'] : null;
        if ((!is_array($canonicalFaces) && !is_array($sourceFaces)) || !is_array($localizedPayload['cardFaces'] ?? null)) {
            return $localizedPayload;
        }

        foreach ($localizedPayload['cardFaces'] as $index => $localizedFace) {
            $canonicalFace = $canonicalFaces[$index] ?? null;
            $sourceFace = $sourceFaces[$index] ?? null;
            if (
                !is_array($localizedFace)
                || (
                    !is_array($canonicalFace)
                    && (!is_array($sourceFace) || !array_key_exists('typeLine', $sourceFace))
                )
            ) {
                continue;
            }

            if (is_array($canonicalFace) && array_key_exists('typeLine', $canonicalFace)) {
                $localizedPayload['cardFaces'][$index]['typeLine'] = $canonicalFace['typeLine'];
                continue;
            }

            $localizedPayload['cardFaces'][$index]['typeLine'] = $sourceFace['typeLine'];
        }

        return $localizedPayload;
    }

    /**
     * @param list<array<string,mixed>> $payloads
     *
     * @return array<string,array<string,mixed>>
     */
    private function canonicalDeckTypeLinesByScryfallId(array $payloads, CardLocalizationService $localization): array
    {
        $scryfallIds = array_values(array_unique(array_filter(
            array_map(
                static fn (array $payload): string => trim((string) ($payload['scryfallId'] ?? '')),
                $payloads,
            ),
            static fn (string $scryfallId): bool => $scryfallId !== '',
        )));
        if ($scryfallIds === []) {
            return [];
        }

        return $localization->localizedPayloadLookupForScryfallIds($scryfallIds, [LanguageCatalog::DEFAULT_LANGUAGE])[LanguageCatalog::DEFAULT_LANGUAGE] ?? [];
    }
}
