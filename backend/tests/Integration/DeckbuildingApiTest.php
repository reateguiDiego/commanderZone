<?php

namespace App\Tests\Integration;

use App\Domain\Card\Card;
use App\Domain\Deck\Deck;
use App\Domain\Deck\DeckCard;

class DeckbuildingApiTest extends ApiTestCase
{
    public function testTokenPrintPoolDoesNotHydrateEveryCandidate(): void
    {
        $token = $this->registerAndLogin();
        $allowed = [];
        for ($i = 0; $i < 30; ++$i) {
            $card = $this->seedCard('pool-token-'.$i, 'Pool Token', [
                'oracle_id' => 'shared-token-oracle',
                'type_line' => 'Token Creature — Plant',
                'oracle_text' => 'Full token text must remain available.',
            ]);
            $allowed[] = $card->scryfallId();
        }
        $producer = $this->seedCard('pool-producer', 'Pool Producer', [
            'all_parts' => [['id' => $allowed[0], 'component' => 'token', 'name' => 'Pool Token']],
        ]);
        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Token pool', 'cards' => [['scryfallId' => $producer->scryfallId()]],
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = $this->jsonResponse()['deck']['id'];
        $this->entityManager->clear();
        $deck = $this->entityManager->find(Deck::class, $deckId);
        $performance = static::getContainer()->get(\App\Infrastructure\Observability\RequestPerformanceContext::class);
        $performance->reset();
        $payload = (new \App\Application\Deck\DeckDerivedTokenResolver($this->entityManager))->resolve($deck);
        self::assertCount(1, $payload['data']);
        self::assertContains($payload['data'][0]['token']['scryfallId'], $allowed);
        self::assertSame('Full token text must remain available.', $payload['data'][0]['token']['oracleText']);
        self::assertLessThanOrEqual(2, count($this->entityManager->getUnitOfWork()->getIdentityMap()[Card::class] ?? []));
        self::assertLessThan(10, $performance->metrics()['rows'], 'The 30 candidate image payloads must stay in PostgreSQL.');
    }

    public function testTokenPrintPoolAcceptsFaceImagesAndRejectsMissingImages(): void
    {
        $token = $this->registerAndLogin();
        $sourceToken = $this->seedCard('no-image-token', 'Token', [
            'oracle_id' => 'face-token-oracle', 'image_uris' => [],
        ]);
        $this->seedCard('invalid-image-token', 'Token', [
            'oracle_id' => 'face-token-oracle', 'image_uris' => ['normal' => '', 'small' => 123],
        ]);
        $faceToken = $this->seedCard('face-image-token', 'Token', [
            'oracle_id' => 'face-token-oracle', 'image_uris' => [],
            'card_faces' => [['name' => 'Token front', 'image_uris' => ['normal' => 'https://example.test/token.png']]],
        ]);
        $producer = $this->seedCard('face-producer', 'Face Producer', [
            'all_parts' => [['id' => $sourceToken->scryfallId(), 'component' => 'token', 'name' => 'Token']],
        ]);
        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Face token pool', 'cards' => [['scryfallId' => $producer->scryfallId()]],
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = $this->jsonResponse()['deck']['id'];
        $this->entityManager->clear();
        $payload = (new \App\Application\Deck\DeckDerivedTokenResolver($this->entityManager))
            ->resolve($this->entityManager->find(Deck::class, $deckId));
        self::assertSame($faceToken->scryfallId(), $payload['data'][0]['token']['scryfallId']);
        self::assertSame([], $payload['unresolved']);
    }

    public function testDeckCreationGeneratesStableSlugAndResolvesByOwner(): void
    {
        $token = $this->registerAndLogin('deck-slug-owner@example.test', 'Deck Slug Owner');
        $otherToken = $this->registerAndLogin('deck-slug-other@example.test', 'Deck Slug Other');

        $this->jsonRequest('POST', '/decks', ['name' => 'Fancy Deck'], $token);
        self::assertResponseStatusCodeSame(201);
        $created = $this->jsonResponse()['deck'];
        $deckId = (string) $created['id'];
        $slug = (string) $created['slug'];
        self::assertSame($this->currentUserId($token), $created['creatorUserId']);
        self::assertSame(0, $created['likes']);
        self::assertSame(0, $created['copies']);
        self::assertMatchesRegularExpression('/^deck-fancy-deck-commander-[a-z0-9]{8}$/', $slug);

        $this->jsonRequest('POST', '/decks', ['name' => 'Fancy Deck'], $token);
        self::assertResponseStatusCodeSame(201);
        self::assertNotSame($slug, (string) $this->jsonResponse()['deck']['slug']);

        $this->jsonRequest('GET', '/decks/by-slug/'.$slug, token: $token);
        self::assertResponseIsSuccessful();
        self::assertSame($deckId, $this->jsonResponse()['deck']['id']);

        $this->jsonRequest('GET', '/decks/by-slug/'.$slug, token: $otherToken);
        self::assertResponseStatusCodeSame(404);

        $this->jsonRequest('PATCH', '/decks/'.$deckId, ['name' => 'Renamed Deck'], $token);
        self::assertResponseIsSuccessful();
        self::assertSame($slug, $this->jsonResponse()['deck']['slug']);
    }

    public function testDeckVisualsCanBeCreatedAndUpdatedWithSupportedAssets(): void
    {
        $token = $this->registerAndLogin('deck-visuals@example.test', 'Deck Visuals');

        $this->jsonRequest('POST', '/decks', [
            'name' => 'Visual Deck',
            'backgroundName' => 'free_g_2',
            'sleevesName' => 'azorius_1',
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];
        self::assertSame('free_g_2', $this->jsonResponse()['deck']['backgroundName']);
        self::assertSame('azorius_1', $this->jsonResponse()['deck']['sleevesName']);

        $this->jsonRequest('GET', '/decks', token: $token);
        self::assertResponseIsSuccessful();
        self::assertSame('free_g_2', $this->jsonResponse()['data'][0]['backgroundName']);
        self::assertSame('azorius_1', $this->jsonResponse()['data'][0]['sleevesName']);

        $storedDeck = $this->storedDeck($deckId);
        self::assertSame('free_g_2', $storedDeck->backgroundName());
        self::assertSame('azorius_1', $storedDeck->sleevesName());

        $this->jsonRequest('PATCH', '/decks/'.$deckId, [
            'backgroundName' => 'free_w_2',
            'sleevesName' => 'dimir_1',
        ], $token);
        self::assertResponseIsSuccessful();
        self::assertSame('free_w_2', $this->jsonResponse()['deck']['backgroundName']);
        self::assertSame('dimir_1', $this->jsonResponse()['deck']['sleevesName']);

        $updatedDeck = $this->storedDeck($deckId);
        self::assertSame('free_w_2', $updatedDeck->backgroundName());
        self::assertSame('dimir_1', $updatedDeck->sleevesName());

        $this->jsonRequest('PATCH', '/decks/'.$deckId, ['backgroundName' => '../invalid'], $token);
        self::assertResponseStatusCodeSame(400);
        self::assertSame('Deck background is invalid.', $this->jsonResponse()['error']);
        self::assertSame('free_w_2', $this->storedDeck($deckId)->backgroundName());

        $this->jsonRequest('PATCH', '/decks/'.$deckId, ['sleevesName' => 'o_12'], $token);
        self::assertResponseStatusCodeSame(400);
        self::assertSame('Deck sleeves are invalid.', $this->jsonResponse()['error']);
        self::assertSame('dimir_1', $this->storedDeck($deckId)->sleevesName());
    }

    public function testQuickBuildGeneratesSlugFromCommanderAndDeckName(): void
    {
        $token = $this->registerAndLogin('quick-build-slug@example.test', 'Quick Build Slug');
        $commander = $this->seedCard('00000000-0000-0000-0000-000000009001', 'Atraxa, Grand Unifier', [
            'type_line' => 'Legendary Creature',
        ]);

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Superfriends Control',
            'backgroundName' => 'free_u_2',
            'sleevesName' => 'grixis_1',
            'cards' => [
                ['scryfallId' => $commander->scryfallId(), 'quantity' => 1, 'section' => DeckCard::SECTION_COMMANDER],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);

        $deck = $this->jsonResponse()['deck'];
        self::assertSame($this->currentUserId($token), $deck['creatorUserId']);
        self::assertSame(0, $deck['likes']);
        self::assertSame(0, $deck['copies']);
        self::assertSame('free_u_2', $deck['backgroundName']);
        self::assertSame('grixis_1', $deck['sleevesName']);
        self::assertMatchesRegularExpression(
            '/^atraxa-grand-unifier-superfriends-control-commander-[a-z0-9]{8}$/',
            (string) $deck['slug'],
        );
    }

    public function testDeckShowMapsCardGameChangerFlag(): void
    {
        $token = $this->registerAndLogin('deck-game-changer@example.test', 'Deck Game Changer');
        $commander = $this->seedCard('00000000-0000-0000-0000-000000009011', 'Game Changer Commander', [
            'type_line' => 'Legendary Creature',
            'game_changer' => true,
        ]);

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Game Changer Deck',
            'cards' => [
                ['scryfallId' => $commander->scryfallId(), 'quantity' => 1, 'section' => DeckCard::SECTION_COMMANDER],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('GET', '/decks/'.$deckId, token: $token);
        self::assertResponseIsSuccessful();

        $cards = $this->jsonResponse()['deck']['cards'] ?? [];
        self::assertIsArray($cards);
        self::assertSame(true, $cards[0]['card']['isGameChanger'] ?? null);
    }

    public function testCommanderIllegalCardsDoNotContributeToBracketAnalysis(): void
    {
        $token = $this->registerAndLogin('bracket-illegal-cards@example.test', 'Bracket Illegal');
        $illegalSpike = $this->seedCard('00000000-0000-0000-0000-000000009021', 'Armageddon', [
            'type_line' => 'Sorcery',
            'legalities' => ['commander' => 'banned'],
        ]);
        $normalCard = $this->seedCard('00000000-0000-0000-0000-000000009022', 'Normal Card', [
            'type_line' => 'Instant',
        ]);
        $this->insertBracketAnalysisProfile($illegalSpike, [
            'commander_legal' => false,
            'commander_banned' => true,
            'is_game_changer' => true,
            'roles' => ['fast_mana', 'tutor', 'extra_turn'],
            'subroles' => ['true_tutor'],
            'power_flags' => ['fast_mana', 'free_interaction', 'compact_wincon', 'cedh_staple'],
            'is_fast_mana' => true,
            'is_free_interaction' => true,
            'is_efficient_tutor' => true,
            'is_cedh_staple' => true,
        ]);
        $this->insertBracketAnalysisProfile($normalCard);

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Illegal Bracket',
            'cards' => [
                ['scryfallId' => $illegalSpike->scryfallId(), 'quantity' => 1, 'section' => DeckCard::SECTION_MAIN],
                ['scryfallId' => $normalCard->scryfallId(), 'quantity' => 1, 'section' => DeckCard::SECTION_MAIN],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('GET', '/decks/'.$deckId.'/analysis', token: $token);
        self::assertResponseIsSuccessful();
        $analysis = $this->jsonResponse();

        self::assertSame(0, $analysis['bracketSignals']['gameChangerSignal']['count']);
        self::assertSame(0, $analysis['bracketSignals']['massLandDenialSignal']['count']);
        self::assertSame(0, $analysis['bracketSignals']['extraTurnSignal']['count']);
        self::assertSame(0, $analysis['bracketSignals']['nonLandTutorSignal']['count']);
        self::assertSame(0, $analysis['bracketSignals']['fastManaSignal']['count']);
        self::assertSame(0, $analysis['bracketSignals']['freeInteractionSignal']['count']);
        self::assertSame(0, $analysis['bracketSignals']['compactWinconSignal']['count']);
        self::assertSame(0, $analysis['bracket']['officialSignals']['gameChangers']['count']);
        self::assertSame(1, $analysis['bracket']['floor']);
    }

    public function testPublicSlugRefreshesWhenPublicDeckNameOrCommanderChanges(): void
    {
        $token = $this->registerAndLogin('public-slug-refresh@example.test', 'Public Slug Refresh');
        $firstCommander = $this->seedCard('00000000-0000-0000-0000-000000009101', 'Atraxa, Grand Unifier', [
            'type_line' => 'Legendary Creature',
        ]);
        $secondCommander = $this->seedCard('00000000-0000-0000-0000-000000009102', 'The Ur-Dragon', [
            'type_line' => 'Legendary Creature',
        ]);
        $island = $this->seedCard('00000000-0000-0000-0000-000000009103', 'Island', [
            'type_line' => 'Basic Land - Island',
        ]);
        $solRing = $this->seedCard('00000000-0000-0000-0000-000000009104', 'Sol Ring', [
            'type_line' => 'Artifact',
        ]);

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Superfriends Control',
            'visibility' => Deck::VISIBILITY_PUBLIC,
            'cards' => [
                ['scryfallId' => $firstCommander->scryfallId(), 'quantity' => 1, 'section' => DeckCard::SECTION_COMMANDER],
                ['scryfallId' => $island->scryfallId(), 'quantity' => 99, 'section' => DeckCard::SECTION_MAIN],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);

        $created = $this->jsonResponse()['deck'];
        $deckId = (string) $created['id'];
        $editorSlug = (string) $created['slug'];
        $initialPublicSlug = (string) $created['publicSlug'];
        $suffix = $this->slugSuffix($initialPublicSlug);
        self::assertSame("atraxa-grand-unifier-superfriends-control-commander-$suffix", $initialPublicSlug);

        $this->jsonRequest('POST', '/decks/'.$deckId.'/cards', [
            'scryfallId' => $solRing->scryfallId(),
            'quantity' => 1,
            'section' => DeckCard::SECTION_MAIN,
        ], $token);
        self::assertResponseIsSuccessful();
        self::assertSame($initialPublicSlug, (string) $this->jsonResponse()['deck']['publicSlug']);

        $this->jsonRequest('PATCH', '/decks/'.$deckId, ['name' => 'Poison Control'], $token);
        self::assertResponseIsSuccessful();
        $renamed = $this->jsonResponse()['deck'];
        self::assertSame($editorSlug, (string) $renamed['slug']);
        self::assertSame("atraxa-grand-unifier-poison-control-commander-$suffix", (string) $renamed['publicSlug']);

        $this->jsonRequest('PUT', '/decks/'.$deckId.'/commanders', [
            'cards' => [
                ['scryfallId' => $secondCommander->scryfallId()],
            ],
        ], $token);
        self::assertResponseIsSuccessful();
        $recommanded = $this->jsonResponse()['deck'];
        self::assertSame($editorSlug, (string) $recommanded['slug']);
        self::assertSame("the-ur-dragon-poison-control-commander-$suffix", (string) $recommanded['publicSlug']);
    }

    public function testDeckSlugsIncludeBothCommandersAndFormat(): void
    {
        $token = $this->registerAndLogin('dual-public-slug@example.test', 'Dual Public Slug');
        $firstCommander = $this->seedCard('00000000-0000-0000-0000-000000009111', 'Tymna the Weaver', [
            'type_line' => 'Legendary Creature',
        ]);
        $secondCommander = $this->seedCard('00000000-0000-0000-0000-000000009112', 'Thrasios, Triton Hero', [
            'type_line' => 'Legendary Creature',
        ]);
        $island = $this->seedCard('00000000-0000-0000-0000-000000009113', 'Island', [
            'type_line' => 'Basic Land - Island',
        ]);

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Partner Value',
            'visibility' => Deck::VISIBILITY_PUBLIC,
            'cards' => [
                ['scryfallId' => $firstCommander->scryfallId(), 'quantity' => 1, 'section' => DeckCard::SECTION_COMMANDER],
                ['scryfallId' => $secondCommander->scryfallId(), 'quantity' => 1, 'section' => DeckCard::SECTION_COMMANDER],
                ['scryfallId' => $island->scryfallId(), 'quantity' => 98, 'section' => DeckCard::SECTION_MAIN],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);

        $deck = $this->jsonResponse()['deck'];
        self::assertMatchesRegularExpression(
            '/^tymna-the-weaver-thrasios-triton-hero-partner-value-commander-[a-z0-9]{8}$/',
            (string) $deck['slug'],
        );
        self::assertMatchesRegularExpression(
            '/^tymna-the-weaver-thrasios-triton-hero-partner-value-commander-[a-z0-9]{8}$/',
            (string) $deck['publicSlug'],
        );
    }

    public function testDeckSelectedInRoomCannotBeDeleted(): void
    {
        $token = $this->registerAndLogin('deck-in-room@example.test', 'Deck In Room');

        $this->jsonRequest('POST', '/decks', ['name' => 'Room Deck'], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('POST', '/rooms', ['visibility' => 'private', 'maxPlayers' => 2, 'deckId' => $deckId], $token);
        self::assertResponseStatusCodeSame(201);

        $this->jsonRequest('DELETE', '/decks/'.$deckId, token: $token);
        self::assertResponseStatusCodeSame(409);
        self::assertSame('deck.in_use', $this->jsonResponse()['code']);
        self::assertSame('This deck cannot be deleted because it is being used in a game.', $this->jsonResponse()['error']);

        $this->jsonRequest('GET', '/decks/'.$deckId, token: $token);
        self::assertResponseIsSuccessful();
    }

    public function testCommanderValidationPersistsDeckValidity(): void
    {
        $token = $this->registerAndLogin('deck-validity@example.test', 'Deck Validity');
        $commander = $this->seedCard('00000000-0000-0000-0000-000000000801', 'Persisted Commander', [
            'type_line' => 'Legendary Creature',
        ]);
        $alternateCommanderPrint = $this->seedCard('00000000-0000-0000-0000-000000000803', 'Persisted Commander', [
            'type_line' => 'Legendary Creature',
            'set' => 'alt',
            'collector_number' => '2',
        ]);
        $island = $this->seedCard('00000000-0000-0000-0000-000000000802', 'Island', [
            'type_line' => 'Basic Land - Island',
        ]);

        $this->jsonRequest('POST', '/decks', ['name' => 'Persisted Validity'], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('POST', '/decks/'.$deckId.'/validate-commander', token: $token);
        self::assertResponseIsSuccessful();
        self::assertFalse($this->jsonResponse()['valid']);
        $this->assertDeckValidity($deckId, false);

        $this->jsonRequest('POST', '/decks/'.$deckId.'/cards', [
            'scryfallId' => $commander->scryfallId(),
            'quantity' => 1,
            'section' => DeckCard::SECTION_COMMANDER,
        ], $token);
        self::assertResponseIsSuccessful();
        $this->jsonRequest('POST', '/decks/'.$deckId.'/cards', [
            'scryfallId' => $island->scryfallId(),
            'quantity' => 99,
            'section' => DeckCard::SECTION_MAIN,
        ], $token);
        self::assertResponseIsSuccessful();

        $this->jsonRequest('POST', '/decks/'.$deckId.'/validate-commander', token: $token);
        self::assertResponseIsSuccessful();
        self::assertTrue($this->jsonResponse()['valid']);
        $this->assertDeckValidity($deckId, true);

        $commanderDeckCardId = $this->storedDeckCardId($deckId, 'Persisted Commander', DeckCard::SECTION_COMMANDER);
        $this->jsonRequest('PATCH', '/decks/'.$deckId.'/cards/'.$commanderDeckCardId.'/printing', [
            'scryfallId' => $alternateCommanderPrint->scryfallId(),
        ], $token);
        self::assertResponseIsSuccessful();
        self::assertTrue($this->jsonResponse()['deck']['valid']);
        $this->assertDeckValidity($deckId, true);
    }

    public function testDeckImportPersistsDeckValidity(): void
    {
        $token = $this->registerAndLogin('deck-import-validity@example.test', 'Deck Import Validity');
        $commander = $this->seedCard('00000000-0000-0000-0000-000000000804', 'Import Valid Commander', [
            'type_line' => 'Legendary Creature',
        ]);
        $this->seedCard('00000000-0000-0000-0000-000000000805', 'Island', [
            'type_line' => 'Basic Land - Island',
        ]);

        $this->jsonRequest('POST', '/decks', ['name' => 'Import Validity'], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('POST', '/decks/'.$deckId.'/import', [
            'decklist' => <<<TXT
Deck
1 Island
TXT,
        ], $token);
        self::assertResponseIsSuccessful();
        self::assertFalse($this->jsonResponse()['deck']['valid']);
        $this->assertDeckValidity($deckId, false);

        $this->jsonRequest('POST', '/decks/'.$deckId.'/import', [
            'commanderScryfallId' => $commander->scryfallId(),
            'decklist' => <<<TXT
Deck
1 Import Valid Commander
99 Island
TXT,
        ], $token);
        self::assertResponseIsSuccessful();
        self::assertTrue($this->jsonResponse()['deck']['valid']);
        $this->assertDeckValidity($deckId, true);
    }

    public function testFoldersDecksCardsImportAndOwnership(): void
    {
        $token = $this->registerAndLogin('owner@example.test', 'Owner');
        $otherToken = $this->registerAndLogin('other@example.test', 'Other');
        $solRing = $this->seedCard('00000000-0000-0000-0000-000000000001', 'Sol Ring', [
            'mana_cost' => '{1}',
            'type_line' => 'Artifact',
            'oracle_text' => '{T}: Add {C}{C}.',
            'set' => 'tst',
            'collector_number' => '1',
        ]);
        $island = $this->seedCard('00000000-0000-0000-0000-000000000002', 'Island', [
            'type_line' => 'Basic Land - Island',
            'set' => 'tst',
            'collector_number' => '2',
        ]);
        $plantToken = $this->seedCard('00000000-0000-0000-0000-000000000003', 'Plant Token', [
            'type_line' => 'Token Creature - Plant',
            'set' => 'ttk',
            'collector_number' => '1',
        ]);
        $tokenProducer = $this->seedCard('00000000-0000-0000-0000-000000000004', 'Avenger of Zendikar', [
            'type_line' => 'Creature - Elemental',
            'oracle_text' => 'Create a 0/1 green Plant creature token.',
            'power' => '5',
            'toughness' => '5',
            'set' => 'tst',
            'collector_number' => '3',
            'card_faces' => [
                [
                    'name' => 'Avenger of Zendikar',
                    'mana_cost' => '{5}{G}{G}',
                    'type_line' => 'Creature - Elemental',
                    'oracle_text' => 'Create a 0/1 green Plant creature token.',
                    'power' => '5',
                    'toughness' => '5',
                    'colors' => ['G'],
                    'image_uris' => ['normal' => 'https://cards.scryfall.io/avenger-front.jpg'],
                ],
                [
                    'name' => 'Awakened Garden',
                    'type_line' => 'Creature - Plant',
                    'oracle_text' => 'Reach',
                    'power' => '0',
                    'toughness' => '1',
                    'colors' => ['G'],
                    'image_uris' => ['normal' => 'https://cards.scryfall.io/avenger-back.jpg'],
                ],
            ],
            'all_parts' => [
                [
                    'id' => $plantToken->scryfallId(),
                    'component' => 'token',
                    'name' => 'Plant Token',
                    'type_line' => 'Token Creature - Plant',
                    'uri' => 'https://api.scryfall.com/cards/'.$plantToken->scryfallId(),
                ],
            ],
        ]);
        $alternateTokenProducer = $this->seedCard('00000000-0000-0000-0000-000000000006', 'Avenger of Zendikar', [
            'type_line' => 'Creature - Elemental',
            'oracle_text' => 'Create a 0/1 green Plant creature token.',
            'power' => '5',
            'toughness' => '5',
            'set' => 'alt',
            'collector_number' => '7',
        ]);
        $balaGed = $this->seedCard('00000000-0000-0000-0000-000000000005', 'Bala Ged Recovery // Bala Ged Sanctuary', [
            'type_line' => 'Sorcery // Land',
            'oracle_text' => 'Return target card from your graveyard to your hand.',
            'set' => 'tst',
            'collector_number' => '4',
        ]);
        $flavorNamedCard = $this->seedCard('00000000-0000-0000-0000-000000000007', 'Arcane Signet', [
            'type_line' => 'Artifact',
            'set' => 'tst',
            'collector_number' => '5',
            'flavor_name' => 'The Vault Key',
        ]);

        $this->jsonRequest('POST', '/deck-folders', ['name' => 'Commander', 'visibility' => 'public'], $token);
        self::assertResponseStatusCodeSame(201);
        $folder = $this->jsonResponse()['folder'];
        $folderId = (string) $folder['id'];
        self::assertSame('public', $folder['visibility']);

        $this->jsonRequest('GET', '/deck-folders', token: $token);
        self::assertResponseIsSuccessful();
        self::assertSame('Commander', $this->jsonResponse()['data'][0]['name']);

        $this->jsonRequest('GET', '/deck-formats', token: $token);
        self::assertResponseIsSuccessful();
        self::assertSame('commander', $this->jsonResponse()['data'][0]['id']);

        $this->jsonRequest('POST', '/decks', ['name' => 'Test Deck', 'folderId' => $folderId, 'visibility' => 'public', 'format' => 'commander'], $token);
        self::assertResponseStatusCodeSame(201);
        $createdDeck = $this->jsonResponse()['deck'];
        $deckId = (string) $createdDeck['id'];
        self::assertSame('commander', $createdDeck['format']);
        self::assertFalse($createdDeck['valid']);
        self::assertSame('public', $createdDeck['visibility']);
        self::assertSame('free_0', $createdDeck['backgroundName']);
        self::assertSame('facedown_card', $createdDeck['sleevesName']);

        $this->jsonRequest('POST', '/decks', ['name' => 'Private Deck', 'folderId' => $folderId, 'visibility' => 'private'], $token);
        self::assertResponseStatusCodeSame(201);

        $this->jsonRequest('GET', '/deck-folders', token: $token);
        self::assertResponseIsSuccessful();
        self::assertSame('public', $this->jsonResponse()['data'][0]['visibility']);

        $this->jsonRequest('PATCH', '/deck-folders/'.$folderId, ['name' => 'Commander', 'visibility' => 'private'], $token);
        self::assertResponseIsSuccessful();
        self::assertSame('private', $this->jsonResponse()['folder']['visibility']);

        $this->jsonRequest('GET', '/decks?folderId='.$folderId, token: $token);
        self::assertResponseIsSuccessful();
        $folderDecks = $this->jsonResponse()['data'];
        self::assertContains($deckId, array_column($folderDecks, 'id'));
        self::assertSame('public', $this->deckById($folderDecks, $deckId)['visibility']);

        $this->jsonRequest('PATCH', '/decks/'.$deckId, ['name' => 'Renamed Deck'], $otherToken);
        self::assertResponseStatusCodeSame(404);

        $this->jsonRequest('POST', '/decklists/parse', [
            'format' => 'moxfield',
            'decklist' => <<<TXT
Commander
1x Missing Commander (TST) 999

Deck
1x Sol Ring (TST) 1
1x Missing Spell
TXT,
        ], $token);
        self::assertResponseIsSuccessful();
        $preview = $this->jsonResponse();
        self::assertSame('moxfield', $preview['format']);
        self::assertSame(3, $preview['summary']['totalCards']);
        self::assertSame(1, $preview['summary']['resolvedCards']);
        self::assertSame(1, $preview['summary']['importedCards']);
        self::assertSame(2, $preview['summary']['missingCards']);
        self::assertCount(2, $preview['missingCards']);

        $this->jsonRequest('POST', '/decklists/parse', [
            'decklist' => <<<TXT
Commander
1x Missing Commander (TST) 999

Deck
1x Sol Ring (TST) 1
TXT,
        ], $token);
        self::assertResponseIsSuccessful();
        self::assertSame('moxfield', $this->jsonResponse()['format']);
        self::assertSame('moxfield', $this->jsonResponse()['summary']['format']);

        $this->jsonRequest('POST', '/decklists/parse', [
            'decklist' => <<<TXT
Commanders (1)
1 Missing Commander (TST) 999

Artifacts (1)
1 Sol Ring (TST) 1
TXT,
        ], $token);
        self::assertResponseIsSuccessful();
        self::assertSame('archidekt', $this->jsonResponse()['format']);
        self::assertSame('archidekt', $this->jsonResponse()['summary']['format']);

        $this->jsonRequest('GET', '/decks/'.$deckId, token: $token);
        self::assertResponseIsSuccessful();
        self::assertCount(0, $this->jsonResponse()['deck']['cards']);
        self::assertSame('free_0', $this->jsonResponse()['deck']['backgroundName']);
        self::assertSame('facedown_card', $this->jsonResponse()['deck']['sleevesName']);

        $this->jsonRequest('POST', '/decks/'.$deckId.'/cards', [
            'scryfallId' => $solRing->scryfallId(),
            'quantity' => 1,
            'section' => 'main',
        ], $token);
        self::assertResponseStatusCodeSame(201);

        $this->jsonRequest('POST', '/decks/'.$deckId.'/cards', [
            'scryfallId' => $solRing->scryfallId(),
            'quantity' => 2,
            'section' => 'main',
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $deck = $this->jsonResponse()['deck'];
        self::assertSame(3, $deck['cards'][0]['quantity']);
        $deckCardId = (string) $deck['cards'][0]['id'];

        $this->jsonRequest('PATCH', '/decks/'.$deckId.'/cards/'.$deckCardId, [
            'quantity' => 1,
            'section' => 'commander',
        ], $token);
        self::assertResponseIsSuccessful();
        self::assertSame('commander', $this->jsonResponse()['deck']['cards'][0]['section']);

        $this->jsonRequest('DELETE', '/decks/'.$deckId.'/cards/'.$deckCardId, token: $token);
        self::assertResponseIsSuccessful();
        self::assertCount(0, $this->jsonResponse()['deck']['cards']);

        $this->jsonRequest('POST', '/decks/'.$deckId.'/import', [
            'decklist' => <<<TXT
Deck
1x Sol Ring (TST) 1
2x Island (TST) 2
TXT,
        ], $token);
        self::assertResponseIsSuccessful();
        $response = $this->jsonResponse();
        self::assertSame('moxfield', $response['format']);
        self::assertSame('moxfield', $response['summary']['format']);
        self::assertSame([], $response['missing']);
        self::assertSame(3, $response['summary']['totalCards']);
        self::assertSame(3, $response['summary']['resolvedCards']);
        self::assertSame(3, $response['summary']['importedCards']);
        self::assertSame(0, $response['summary']['missingCards']);
        self::assertSame([], $response['missingCards']);
        self::assertCount(2, $response['deck']['cards']);
        self::assertContains($island->scryfallId(), array_map(static fn (array $card) => $card['card']['scryfallId'], $response['deck']['cards']));

        $this->jsonRequest('POST', '/decks', ['name' => 'Import Rules Deck'], $token);
        self::assertResponseStatusCodeSame(201);
        $importRulesDeckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('POST', '/decks/'.$importRulesDeckId.'/import', [
            'commanderScryfallId' => $tokenProducer->scryfallId(),
            'decklist' => <<<TXT
Deck
1x Avenger of Zendikar (TST) 3
99x Island (TST) 2
TXT,
        ], $token);
        self::assertResponseIsSuccessful();
        $response = $this->jsonResponse();
        self::assertSame(100, $response['summary']['totalCards']);
        self::assertSame(1, $response['summary']['commanderCount']);
        self::assertSame(99, $response['summary']['mainCount']);
        self::assertSame(1, $this->lineByScryfallId($response['deck']['cards'], $tokenProducer->scryfallId(), 'commander')['quantity']);
        self::assertNull($this->lineByScryfallIdOrNull($response['deck']['cards'], $tokenProducer->scryfallId(), 'main'));

        $this->jsonRequest('POST', '/decks/'.$importRulesDeckId.'/import', [
            'commanderScryfallId' => $tokenProducer->scryfallId(),
            'decklist' => <<<TXT
Deck
1x Avenger of Zendikar (ALT) 7
99x Island (TST) 2
TXT,
        ], $token);
        self::assertResponseIsSuccessful();
        $response = $this->jsonResponse();
        self::assertSame(1, $this->lineByScryfallId($response['deck']['cards'], $tokenProducer->scryfallId(), 'commander')['quantity']);
        self::assertNull($this->lineByScryfallIdOrNull($response['deck']['cards'], $alternateTokenProducer->scryfallId(), 'main'));

        $this->jsonRequest('POST', '/decks/'.$importRulesDeckId.'/import', [
            'commanderScryfallId' => $balaGed->scryfallId(),
            'decklist' => <<<TXT
Deck
1x Bala Ged Recovery
99x Island (TST) 2
TXT,
        ], $token);
        self::assertResponseIsSuccessful();
        $response = $this->jsonResponse();
        self::assertSame(1, $this->lineByScryfallId($response['deck']['cards'], $balaGed->scryfallId(), 'commander')['quantity']);
        self::assertNull($this->lineByScryfallIdOrNull($response['deck']['cards'], $balaGed->scryfallId(), 'main'));

        $this->jsonRequest('POST', '/decks/'.$importRulesDeckId.'/import', [
            'decklist' => '1 Bala Ged Recovery',
        ], $token);
        self::assertResponseIsSuccessful();
        $response = $this->jsonResponse();
        self::assertSame([], $response['missing']);
        self::assertSame($balaGed->scryfallId(), $response['deck']['cards'][0]['card']['scryfallId']);

        $this->jsonRequest('POST', '/decks/'.$importRulesDeckId.'/import', [
            'decklist' => '1 The Vault Key',
        ], $token);
        self::assertResponseIsSuccessful();
        $response = $this->jsonResponse();
        self::assertSame([], $response['missing']);
        self::assertSame($flavorNamedCard->scryfallId(), $response['deck']['cards'][0]['card']['scryfallId']);

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Flavor Quick',
            'cards' => [
                ['name' => 'The Vault Key'],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $response = $this->jsonResponse();
        self::assertSame([], $response['missing']);
        self::assertSame($flavorNamedCard->scryfallId(), $response['deck']['cards'][0]['card']['scryfallId']);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/export?format=plain', token: $token);
        self::assertResponseIsSuccessful();
        self::assertStringContainsString("Deck\n1 Sol Ring", $this->jsonResponse()['content']);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/export?format=moxfield', token: $token);
        self::assertResponseIsSuccessful();
        self::assertStringContainsString('1x Sol Ring (TST) 1', $this->jsonResponse()['content']);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/export?format=archidekt', token: $token);
        self::assertResponseIsSuccessful();
        self::assertSame('archidekt', $this->jsonResponse()['format']);
        self::assertStringContainsString('Mainboard', $this->jsonResponse()['content']);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/analysis', token: $token);
        self::assertResponseIsSuccessful();
        $analysis = $this->jsonResponse();
        self::assertSame(3, $analysis['summary']['totalCards']);
        self::assertSame(2, $analysis['summary']['landCount']);
        self::assertSame(1, $analysis['summary']['nonLandCount']);
        self::assertSame(1, $analysis['summary']['artifactCount']);
        self::assertArrayHasKey('manaCurve', $analysis);
        self::assertArrayHasKey('colorRequirement', $analysis);
        self::assertArrayHasKey('manaProduction', $analysis);
        self::assertArrayHasKey('curvePlayability', $analysis);
        self::assertArrayHasKey('bracketSignals', $analysis);
        self::assertArrayHasKey('manaEfficiencySignal', $analysis['bracketSignals']);
        self::assertArrayHasKey('bracket', $analysis);
        self::assertContains($analysis['bracket']['bracket'], [1, 2, 3, 4, 5]);
        self::assertSame('commander_brackets_beta_v1', $analysis['bracket']['method']);
        self::assertArrayHasKey('explanation', $analysis['bracket']);
        self::assertCount(5, $analysis['bracket']['explanation']['officialCriteria']);
        self::assertArrayHasKey('manaEfficiency', $analysis['bracket']['explanation']['differenceModel']);
        self::assertArrayHasKey('snapshot', $analysis);
        self::assertFalse($analysis['snapshot']['hit']);
        self::assertSame('missing', $analysis['snapshot']['reason']);
        self::assertArrayHasKey('deckHash', $analysis['snapshot']);
        self::assertArrayHasKey('optionsHash', $analysis['snapshot']);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/analysis', token: $token);
        self::assertResponseIsSuccessful();
        $cachedAnalysis = $this->jsonResponse();
        self::assertTrue($cachedAnalysis['snapshot']['hit']);
        self::assertSame('fresh', $cachedAnalysis['snapshot']['reason']);
        self::assertSame($analysis['snapshot']['deckHash'], $cachedAnalysis['snapshot']['deckHash']);
        self::assertSame($analysis['snapshot']['optionsHash'], $cachedAnalysis['snapshot']['optionsHash']);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/analysis?includeSideboard=true&includeMaybeboard=true&curvePlayabilityMode=draw&manaSourcesMode=landsAndRamp', token: $token);
        self::assertResponseIsSuccessful();
        self::assertSame('draw', $this->jsonResponse()['options']['curvePlayabilityMode']);

        $this->jsonRequest('POST', '/decks/'.$deckId.'/validate-commander', token: $token);
        self::assertResponseIsSuccessful();
        $validation = $this->jsonResponse();
        self::assertFalse($validation['valid']);
        self::assertSame('commander', $validation['format']);
        self::assertArrayHasKey('counts', $validation);
        self::assertArrayHasKey('commander', $validation);
        self::assertNotEmpty($validation['errors']);
        self::assertArrayHasKey('warnings', $validation);
        self::assertContains('commander.missing', array_column($validation['errors'], 'code'));

        $this->jsonRequest('POST', '/decks/'.$deckId.'/cards', [
            'scryfallId' => $tokenProducer->scryfallId(),
            'quantity' => 1,
            'section' => 'sideboard',
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $tokenProducerLine = $this->lineByScryfallId($this->jsonResponse()['deck']['cards'], $tokenProducer->scryfallId(), 'sideboard');

        $this->jsonRequest('POST', '/decks/'.$deckId.'/cards', [
            'scryfallId' => $island->scryfallId(),
            'quantity' => 1,
            'section' => 'maybeboard',
        ], $token);
        self::assertResponseStatusCodeSame(201);

        $this->jsonRequest('PATCH', '/decks/'.$deckId.'/cards', [
            'cards' => [
                ['deckCardId' => $tokenProducerLine['id'], 'section' => 'maybeboard'],
            ],
        ], $token);
        self::assertResponseIsSuccessful();
        self::assertSame('maybeboard', $this->lineByScryfallId($this->jsonResponse()['deck']['cards'], $tokenProducer->scryfallId(), 'maybeboard')['section']);

        $this->jsonRequest('GET', '/decks/'.$deckId, token: $token);
        self::assertResponseIsSuccessful();
        $deckLine = $this->lineByScryfallId($this->jsonResponse()['deck']['cards'], $tokenProducer->scryfallId(), 'maybeboard');
        self::assertSame('5', $deckLine['card']['power']);
        self::assertSame('5', $deckLine['card']['toughness']);
        self::assertSame('Awakened Garden', $deckLine['card']['cardFaces'][1]['name']);
        self::assertSame('0', $deckLine['card']['cardFaces'][1]['power']);
        self::assertSame('1', $deckLine['card']['cardFaces'][1]['toughness']);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/sections', token: $token);
        self::assertResponseIsSuccessful();
        $sections = $this->jsonResponse();
        self::assertSame(3, $sections['counts']['playableTotal']);
        self::assertSame(2, $sections['counts']['maybeboard']);
        self::assertSame(1, $sections['counts']['tokens']);
        self::assertSame('Plant Token', $sections['sections']['tokens'][0]['token']['name']);
        $sectionLine = $this->lineByScryfallId($sections['sections']['maybeboard'], $tokenProducer->scryfallId(), 'maybeboard');
        self::assertSame('5', $sectionLine['card']['power']);
        self::assertSame('5', $sectionLine['card']['toughness']);
        self::assertSame('Awakened Garden', $sectionLine['card']['cardFaces'][1]['name']);
        self::assertSame('0', $sectionLine['card']['cardFaces'][1]['power']);
        self::assertSame('1', $sectionLine['card']['cardFaces'][1]['toughness']);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/tokens', token: $token);
        self::assertResponseIsSuccessful();
        self::assertSame($deckId, $this->jsonResponse()['deckId']);
        self::assertSame('Plant Token', $this->jsonResponse()['data'][0]['token']['name']);
        self::assertSame([], $this->jsonResponse()['unresolved']);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/analysis', token: $otherToken);
        self::assertResponseStatusCodeSame(404);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/export', token: $otherToken);
        self::assertResponseStatusCodeSame(404);

        $this->jsonRequest('POST', '/decks/'.$deckId.'/import', [
            'decklist' => '1 Sol Ring',
        ], $otherToken);
        self::assertResponseStatusCodeSame(404);

        $this->jsonRequest('POST', '/decks/'.$deckId.'/validate-commander', token: $otherToken);
        self::assertResponseStatusCodeSame(404);
    }

    public function testDeckUsesLocalizedNamesFromBothCardFaces(): void
    {
        $token = $this->registerAndLogin('localized-faces@example.test', 'Localized Faces');
        $derivedToken = $this->seedCard('10000000-0000-0000-0000-000000000053', 'Plant Token', [
            'type_line' => 'Token Creature - Plant',
        ]);
        $english = $this->seedCard('10000000-0000-0000-0000-000000000051', 'Front // Back', [
            'lang' => 'en',
            'set' => 'tst',
            'collector_number' => '1',
            'type_line' => 'Creature',
            'card_faces' => [['name' => 'Front'], ['name' => 'Back']],
            'all_parts' => [[
                'id' => $derivedToken->scryfallId(),
                'component' => 'token',
                'name' => 'Plant Token',
            ]],
        ]);
        $spanishFaces = [
            ['name' => 'Front', 'printed_name' => 'Anverso'],
            ['name' => 'Back', 'printed_name' => 'Reverso'],
        ];
        $spanish = $this->seedCard('10000000-0000-0000-0000-000000000052', 'Front // Back', [
            'lang' => 'es',
            'set' => 'esp',
            'collector_number' => '1',
            'type_line' => 'Creature',
            'card_faces' => $spanishFaces,
        ]);
        // The Scryfall import stores the original face JSON in the locale table.
        $this->entityManager->getConnection()->executeStatement(
            'UPDATE card_print_locale SET card_faces = :faces WHERE print_scryfall_id = :id AND lang = :lang',
            ['faces' => json_encode($spanishFaces, JSON_THROW_ON_ERROR), 'id' => $spanish->scryfallId(), 'lang' => 'es'],
        );
        $names = (new \App\Application\Card\CardLocalizedPayloadResolver($this->entityManager->getConnection()))
            ->displayNamesForScryfallIds([$english->scryfallId()], 'es');
        self::assertSame('Anverso // Reverso', $names[$english->scryfallId()] ?? null);
        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Localized Faces',
            'cards' => [['scryfallId' => $english->scryfallId()]],
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];
        $this->jsonRequest('PATCH', '/me', ['cardLanguage' => 'es'], $token);
        self::assertResponseIsSuccessful();
        $this->jsonRequest('GET', '/decks/'.$deckId, token: $token);
        self::assertResponseIsSuccessful();
        $card = $this->jsonResponse()['deck']['cards'][0]['card'];
        self::assertSame($english->scryfallId(), $card['scryfallId']);
        self::assertSame('Anverso // Reverso', $card['name']);
        self::assertSame('Anverso', $card['cardFaces'][0]['name']);
        self::assertSame('Reverso', $card['cardFaces'][1]['name']);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/sections', token: $token);
        self::assertResponseIsSuccessful();
        $sections = $this->jsonResponse()['sections'];
        self::assertSame('Anverso // Reverso', $sections['main'][0]['card']['name']);
        self::assertSame('Anverso // Reverso', $sections['tokens'][0]['sourceCard']['name'] ?? null);
        foreach (['/tokens', '/tokens/editor'] as $endpoint) {
            $this->jsonRequest('GET', '/decks/'.$deckId.$endpoint, token: $token);
            self::assertResponseIsSuccessful();
            self::assertSame('Anverso // Reverso', $this->jsonResponse()['data'][0]['sourceCard']['name'] ?? null);
        }
    }

    public function testDerivedTokensUseOracleRelationAcrossLocalizedPrints(): void
    {
        $token = $this->registerAndLogin('localized-tokens@example.test', 'Localized Tokens');
        $otherToken = $this->registerAndLogin('localized-tokens-other@example.test', 'Other Tokens');
        $plantToken = $this->seedCard('10000000-0000-0000-0000-000000000001', 'Plant Token', [
            'type_line' => 'Token Creature - Plant',
            'set' => 'ttk',
            'collector_number' => '1',
        ]);
        $this->seedCard('10000000-0000-0000-0000-000000000002', 'Token Maker', [
            'oracle_id' => '10000000-0000-0000-0000-000000000099',
            'type_line' => 'Creature - Druid',
            'oracle_text' => 'Create a 0/1 green Plant creature token.',
            'lang' => 'en',
            'set' => 'eng',
            'collector_number' => '1',
            'all_parts' => [
                [
                    'id' => $plantToken->scryfallId(),
                    'component' => 'token',
                    'name' => 'Plant Token',
                    'uri' => 'https://api.scryfall.com/cards/'.$plantToken->scryfallId(),
                ],
            ],
        ]);
        $spanishPrint = $this->seedCard('10000000-0000-0000-0000-000000000003', 'Token Maker', [
            'oracle_id' => '10000000-0000-0000-0000-000000000099',
            'type_line' => 'Creature - Druid',
            'oracle_text' => 'Create a 0/1 green Plant creature token.',
            'lang' => 'es',
            'printed_name' => 'Creador de fichas',
            'set' => 'spa',
            'collector_number' => '1',
            'all_parts' => [],
        ]);

        $this->jsonRequest('PATCH', '/me', ['cardLanguage' => 'es'], $token);
        self::assertResponseIsSuccessful();

        $this->jsonRequest('POST', '/decks', ['name' => 'Oracle Tokens'], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('POST', '/decks/'.$deckId.'/import', [
            'decklist' => '1 Token Maker',
        ], $token);
        self::assertResponseIsSuccessful();
        $imported = $this->jsonResponse();
        self::assertSame($spanishPrint->scryfallId(), $imported['deck']['cards'][0]['card']['scryfallId']);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/tokens', token: $token);
        self::assertResponseIsSuccessful();
        $tokens = $this->jsonResponse();
        self::assertSame('Plant Token', $tokens['data'][0]['token']['name']);
        self::assertSame(
            'https://cards.scryfall.io/normal/front/10000000-0000-0000-0000-000000000001.jpg',
            $tokens['data'][0]['token']['imageUris']['normal'] ?? null,
        );
        self::assertSame([], $tokens['unresolved']);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/tokens/editor', token: $token);
        self::assertResponseIsSuccessful();
        $editorTokens = $this->jsonResponse();
        self::assertSame('Creador de fichas', $editorTokens['data'][0]['sourceCard']['name'] ?? null);
        self::assertSame($spanishPrint->scryfallId(), $editorTokens['data'][0]['sourceCard']['scryfallId'] ?? null);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/tokens/editor', token: $token);
        self::assertResponseIsSuccessful();
        $cachedEditorTokens = $this->jsonResponse();
        self::assertTrue($cachedEditorTokens['snapshot']['hit'] ?? false);
        self::assertSame('Creador de fichas', $cachedEditorTokens['data'][0]['sourceCard']['name'] ?? null);

        $this->jsonRequest('PATCH', '/me', ['cardLanguage' => 'en'], $token);
        self::assertResponseIsSuccessful();
        $this->jsonRequest('GET', '/decks/'.$deckId.'/tokens/editor', token: $token);
        self::assertResponseIsSuccessful();
        self::assertSame('Token Maker', $this->jsonResponse()['data'][0]['sourceCard']['name'] ?? null);
        $this->jsonRequest('PATCH', '/me', ['cardLanguage' => 'es'], $token);
        self::assertResponseIsSuccessful();

        $this->jsonRequest('GET', '/decks/'.$deckId.'/tokens', token: $otherToken);
        self::assertResponseStatusCodeSame(404);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/sections', token: $token);
        self::assertResponseIsSuccessful();
        $sections = $this->jsonResponse();
        self::assertSame(1, $sections['counts']['tokens']);
        self::assertSame('Plant Token', $sections['sections']['tokens'][0]['token']['name']);
        self::assertSame(
            'https://cards.scryfall.io/normal/front/10000000-0000-0000-0000-000000000001.jpg',
            $sections['sections']['tokens'][0]['token']['imageUris']['normal'] ?? null,
        );
    }

    public function testEditorDerivedTokensUseCompactSnapshotWithoutChangingTableTokenEndpoint(): void
    {
        $token = $this->registerAndLogin('editor-compact-tokens@example.test', 'Editor Compact');
        $otherToken = $this->registerAndLogin('editor-compact-tokens-other@example.test', 'Other Tokens');
        $plantToken = $this->seedCard('10000000-0000-0000-0000-000000000031', 'Plant Token', [
            'type_line' => 'Token Creature - Plant',
            'oracle_text' => 'This field is intentionally omitted from editor token snapshots.',
        ]);
        $producer = $this->seedCard('10000000-0000-0000-0000-000000000032', 'Compact Token Maker', [
            'oracle_id' => '10000000-0000-0000-0000-000000000033',
            'type_line' => 'Creature - Druid',
            'oracle_text' => 'Create a 0/1 green Plant creature token.',
            'all_parts' => [
                [
                    'id' => $plantToken->scryfallId(),
                    'component' => 'token',
                    'name' => 'Plant Token',
                    'uri' => 'https://api.scryfall.com/cards/'.$plantToken->scryfallId(),
                ],
            ],
        ]);

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Editor Tokens',
            'cards' => [
                ['scryfallId' => $producer->scryfallId()],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('GET', '/decks/'.$deckId.'/tokens/editor', token: $token);
        self::assertResponseIsSuccessful();
        $first = $this->jsonResponse();
        $tokenRef = $first['data'][0]['tokenRef'] ?? null;
        self::assertIsString($tokenRef);
        $compactToken = $first['tokens'][$tokenRef] ?? [];
        self::assertSame($deckId, $first['deckId']);
        self::assertArrayNotHasKey('token', $first['data'][0]);
        self::assertSame('Plant Token', $compactToken['name'] ?? null);
        self::assertSame('https://cards.scryfall.io/normal/front/10000000-0000-0000-0000-000000000031.jpg', $compactToken['imageUris']['normal'] ?? null);
        self::assertNull($compactToken['oracleText'] ?? null);
        self::assertArrayNotHasKey('prices', $compactToken);
        self::assertArrayNotHasKey('allParts', $compactToken);
        self::assertFalse($first['snapshot']['hit'] ?? true);
        self::assertSame('missing', $first['snapshot']['reason'] ?? null);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/tokens/editor', token: $token);
        self::assertResponseIsSuccessful();
        $second = $this->jsonResponse();
        self::assertTrue($second['snapshot']['hit'] ?? false);
        self::assertSame('fresh', $second['snapshot']['reason'] ?? null);
        self::assertSame($first['data'][0]['sourceCard']['scryfallId'] ?? null, $second['data'][0]['sourceCard']['scryfallId'] ?? null);
        self::assertSame($first['data'][0]['tokenRef'] ?? null, $second['data'][0]['tokenRef'] ?? null);
        self::assertSame($first['tokens'][$tokenRef]['scryfallId'] ?? null, $second['tokens'][$tokenRef]['scryfallId'] ?? null);
        self::assertSame($first['tokens'][$tokenRef]['imageUris']['normal'] ?? null, $second['tokens'][$tokenRef]['imageUris']['normal'] ?? null);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/tokens', token: $token);
        self::assertResponseIsSuccessful();
        $full = $this->jsonResponse();
        self::assertSame('This field is intentionally omitted from editor token snapshots.', $full['data'][0]['token']['oracleText'] ?? null);
        self::assertArrayHasKey('prices', $full['data'][0]['token']);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/tokens/editor', token: $otherToken);
        self::assertResponseStatusCodeSame(404);
    }

    public function testEditorDerivedTokensDeduplicateRepeatedTokenDefinitions(): void
    {
        $token = $this->registerAndLogin('editor-token-refs@example.test', 'Token Refs');
        $treasureToken = $this->seedCard('10000000-0000-0000-0000-000000000034', 'Treasure Token', [
            'oracle_id' => '10000000-0000-0000-0000-000000000035',
            'type_line' => 'Token Artifact - Treasure',
        ]);
        $clueToken = $this->seedCard('10000000-0000-0000-0000-000000000040', 'Clue Token', [
            'oracle_id' => '10000000-0000-0000-0000-000000000041',
            'type_line' => 'Token Artifact - Clue',
        ]);
        $firstProducer = $this->seedCard('10000000-0000-0000-0000-000000000036', 'Treasure Maker A', [
            'oracle_id' => '10000000-0000-0000-0000-000000000037',
            'type_line' => 'Creature - Pirate',
            'oracle_text' => 'Create a Treasure token.',
            'all_parts' => [
                [
                    'id' => $clueToken->scryfallId(),
                    'component' => 'token',
                    'name' => 'Clue Token',
                    'uri' => 'https://api.scryfall.com/cards/'.$clueToken->scryfallId(),
                ],
                [
                    'id' => $treasureToken->scryfallId(),
                    'component' => 'token',
                    'name' => 'Treasure Token',
                    'uri' => 'https://api.scryfall.com/cards/'.$treasureToken->scryfallId(),
                ],
            ],
        ]);
        $secondProducer = $this->seedCard('10000000-0000-0000-0000-000000000038', 'Treasure Maker B', [
            'oracle_id' => '10000000-0000-0000-0000-000000000039',
            'type_line' => 'Sorcery',
            'oracle_text' => 'Create a Treasure token.',
            'all_parts' => [
                [
                    'id' => $treasureToken->scryfallId(),
                    'component' => 'token',
                    'name' => 'Treasure Token',
                    'uri' => 'https://api.scryfall.com/cards/'.$treasureToken->scryfallId(),
                ],
            ],
        ]);

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Token Refs',
            'cards' => [
                ['scryfallId' => $firstProducer->scryfallId()],
                ['scryfallId' => $secondProducer->scryfallId()],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('GET', '/decks/'.$deckId.'/tokens/editor', token: $token);
        self::assertResponseIsSuccessful();
        $payload = $this->jsonResponse();

        self::assertCount(3, $payload['data']);
        self::assertCount(2, $payload['tokens']);
        $treasureRef = 'scryfall:'.$treasureToken->scryfallId();
        $treasureSources = array_values(array_filter(
            $payload['data'],
            static fn (array $entry): bool => $entry['tokenRef'] === $treasureRef,
        ));
        self::assertCount(2, $treasureSources);
        self::assertArrayNotHasKey('token', $treasureSources[0]);

        $tokenRef = $treasureRef;
        self::assertSame('Treasure Token', $payload['tokens'][$tokenRef]['name'] ?? null);
        self::assertSame($treasureToken->scryfallId(), $payload['tokens'][$tokenRef]['scryfallId'] ?? null);
        self::assertSame([
            $firstProducer->scryfallId(),
            $secondProducer->scryfallId(),
        ], array_map(static fn (array $entry): string => (string) $entry['sourceCard']['scryfallId'], $treasureSources));
    }

    public function testDerivedTokensFallbackToSourceScryfallIdWhenOracleIdIsMissing(): void
    {
        $token = $this->registerAndLogin('fallback-tokens@example.test', 'Fallback Tokens');
        $clueToken = $this->seedCard('10000000-0000-0000-0000-000000000011', 'Clue Token', [
            'type_line' => 'Token Artifact - Clue',
        ]);
        $producer = $this->seedCard('10000000-0000-0000-0000-000000000012', 'Clue Maker', [
            'oracle_id' => null,
            'type_line' => 'Creature - Human',
            'oracle_text' => 'Create a Clue token.',
            'all_parts' => [
                [
                    'id' => $clueToken->scryfallId(),
                    'component' => 'token',
                    'name' => 'Clue Token',
                    'uri' => 'https://api.scryfall.com/cards/'.$clueToken->scryfallId(),
                ],
            ],
        ]);

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Scryfall Fallback',
            'cards' => [
                ['scryfallId' => $producer->scryfallId()],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('GET', '/decks/'.$deckId.'/tokens', token: $token);
        self::assertResponseIsSuccessful();
        $tokens = $this->jsonResponse();
        self::assertSame('Clue Token', $tokens['data'][0]['token']['name']);
        self::assertSame([], $tokens['unresolved']);
    }

    public function testDerivedTokensReturnRandomPrintFromTokenOraclePool(): void
    {
        $token = $this->registerAndLogin('random-token-print@example.test', 'Random Token Print');
        $tokenOracleId = '10000000-0000-0000-0000-000000000040';
        $originalToken = $this->seedCard('10000000-0000-0000-0000-000000000041', 'Plant Token', [
            'oracle_id' => $tokenOracleId,
            'type_line' => 'Token Creature - Plant',
            'set' => 'tok',
            'collector_number' => '1',
        ]);
        $alternateToken = $this->seedCard('10000000-0000-0000-0000-000000000042', 'Plant Token', [
            'oracle_id' => $tokenOracleId,
            'type_line' => 'Token Creature - Plant',
            'set' => 'tok',
            'collector_number' => '2',
        ]);
        $unrelatedSameNameToken = $this->seedCard('10000000-0000-0000-0000-000000000043', 'Plant Token', [
            'oracle_id' => '10000000-0000-0000-0000-000000000044',
            'type_line' => 'Token Creature - Plant',
            'set' => 'tok',
            'collector_number' => '3',
        ]);
        $producer = $this->seedCard('10000000-0000-0000-0000-000000000045', 'Random Plant Maker', [
            'oracle_id' => '10000000-0000-0000-0000-000000000046',
            'type_line' => 'Creature - Druid',
            'oracle_text' => 'Create a 0/1 green Plant creature token.',
            'all_parts' => [
                [
                    'id' => $originalToken->scryfallId(),
                    'component' => 'token',
                    'name' => 'Plant Token',
                    'uri' => 'https://api.scryfall.com/cards/'.$originalToken->scryfallId(),
                ],
            ],
        ]);

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Random Token Prints',
            'cards' => [
                ['scryfallId' => $producer->scryfallId()],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $allowedTokenIds = [$originalToken->scryfallId(), $alternateToken->scryfallId()];
        for ($attempt = 0; $attempt < 5; ++$attempt) {
            $this->jsonRequest('GET', '/decks/'.$deckId.'/tokens', token: $token);
            self::assertResponseIsSuccessful();
            $tokens = $this->jsonResponse();
            $returnedToken = $tokens['data'][0]['token'] ?? null;

            self::assertIsArray($returnedToken);
            self::assertContains($returnedToken['scryfallId'] ?? null, $allowedTokenIds);
            self::assertNotSame($unrelatedSameNameToken->scryfallId(), $returnedToken['scryfallId'] ?? null);
            self::assertNotEmpty($returnedToken['imageUris']['normal'] ?? null);
            self::assertSame([], $tokens['unresolved']);
        }
    }

    public function testDerivedTokensCollapseEquivalentTokenRelationsFromSourceOraclePrints(): void
    {
        $token = $this->registerAndLogin('dedupe-token-relations@example.test', 'Dedupe Tokens');
        $sourceOracleId = '10000000-0000-0000-0000-000000000050';
        $tokenOracleId = '10000000-0000-0000-0000-000000000051';
        $firstTokenPrint = $this->seedCard('10000000-0000-0000-0000-000000000052', 'Elephant Token', [
            'oracle_id' => $tokenOracleId,
            'type_line' => 'Token Creature - Elephant',
            'set' => 'tok',
            'collector_number' => '1',
        ]);
        $secondTokenPrint = $this->seedCard('10000000-0000-0000-0000-000000000053', 'Elephant Token', [
            'oracle_id' => $tokenOracleId,
            'type_line' => 'Token Creature - Elephant',
            'set' => 'tok',
            'collector_number' => '2',
        ]);
        $firstSourcePrint = $this->seedCard('10000000-0000-0000-0000-000000000054', 'Gift Maker', [
            'oracle_id' => $sourceOracleId,
            'type_line' => 'Instant',
            'oracle_text' => 'Create a 3/3 green Elephant creature token.',
            'set' => 'one',
            'collector_number' => '1',
            'all_parts' => [
                [
                    'id' => $firstTokenPrint->scryfallId(),
                    'component' => 'token',
                    'name' => 'Elephant Token',
                    'uri' => 'https://api.scryfall.com/cards/'.$firstTokenPrint->scryfallId(),
                ],
            ],
        ]);
        $this->seedCard('10000000-0000-0000-0000-000000000055', 'Gift Maker', [
            'oracle_id' => $sourceOracleId,
            'type_line' => 'Instant',
            'oracle_text' => 'Create a 3/3 green Elephant creature token.',
            'set' => 'two',
            'collector_number' => '1',
            'all_parts' => [
                [
                    'id' => $secondTokenPrint->scryfallId(),
                    'component' => 'token',
                    'name' => 'Elephant Token',
                    'uri' => 'https://api.scryfall.com/cards/'.$secondTokenPrint->scryfallId(),
                ],
            ],
        ]);

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Dedupe Token Prints',
            'cards' => [
                ['scryfallId' => $firstSourcePrint->scryfallId()],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('GET', '/decks/'.$deckId.'/tokens', token: $token);
        self::assertResponseIsSuccessful();
        $tokens = $this->jsonResponse();

        self::assertCount(1, $tokens['data']);
        self::assertSame('Elephant Token', $tokens['data'][0]['token']['name']);
        self::assertContains($tokens['data'][0]['token']['scryfallId'] ?? null, [
            $firstTokenPrint->scryfallId(),
            $secondTokenPrint->scryfallId(),
        ]);
        self::assertSame([], $tokens['unresolved']);
    }

    public function testDerivedTokensReturnOnlyOneRandomTokenRelationPerSourceCard(): void
    {
        $token = $this->registerAndLogin('single-token-relation@example.test', 'One Token');
        $firstToken = $this->seedCard('10000000-0000-0000-0000-000000000061', 'Clue Token', [
            'oracle_id' => '10000000-0000-0000-0000-000000000062',
            'type_line' => 'Token Artifact - Clue',
        ]);
        $secondToken = $this->seedCard('10000000-0000-0000-0000-000000000063', 'Treasure Token', [
            'oracle_id' => '10000000-0000-0000-0000-000000000064',
            'type_line' => 'Token Artifact - Treasure',
        ]);
        $producer = $this->seedCard('10000000-0000-0000-0000-000000000065', 'Two Token Maker', [
            'oracle_id' => '10000000-0000-0000-0000-000000000066',
            'type_line' => 'Creature - Artificer',
            'oracle_text' => 'Create a Clue token and a Treasure token.',
            'all_parts' => [
                [
                    'id' => $firstToken->scryfallId(),
                    'component' => 'token',
                    'name' => 'Clue Token',
                    'uri' => 'https://api.scryfall.com/cards/'.$firstToken->scryfallId(),
                ],
                [
                    'id' => $secondToken->scryfallId(),
                    'component' => 'token',
                    'name' => 'Treasure Token',
                    'uri' => 'https://api.scryfall.com/cards/'.$secondToken->scryfallId(),
                ],
            ],
        ]);

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'One Token Rel',
            'cards' => [
                ['scryfallId' => $producer->scryfallId()],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('GET', '/decks/'.$deckId.'/tokens', token: $token);
        self::assertResponseIsSuccessful();
        $tokens = $this->jsonResponse();

        self::assertCount(1, $tokens['data']);
        self::assertContains($tokens['data'][0]['token']['scryfallId'] ?? null, [
            $firstToken->scryfallId(),
            $secondToken->scryfallId(),
        ]);
        self::assertSame([], $tokens['unresolved']);
    }

    public function testDerivedTokensReportUnresolvedCatalogRelations(): void
    {
        $token = $this->registerAndLogin('unresolved-tokens@example.test', 'Unresolved Tokens');
        $producer = $this->seedCard('10000000-0000-0000-0000-000000000021', 'Unknown Token Maker', [
            'type_line' => 'Creature - Wizard',
            'oracle_text' => 'Create an unknown token.',
            'all_parts' => [
                [
                    'id' => '10000000-0000-0000-0000-000000000022',
                    'component' => 'token',
                    'name' => 'Unknown Test Token',
                    'uri' => 'https://api.scryfall.com/cards/10000000-0000-0000-0000-000000000022',
                ],
            ],
        ]);

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Unresolved Tokens',
            'cards' => [
                ['scryfallId' => $producer->scryfallId()],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('GET', '/decks/'.$deckId.'/tokens', token: $token);
        self::assertResponseIsSuccessful();
        $tokens = $this->jsonResponse();
        self::assertSame([], $tokens['data']);
        self::assertSame('Unknown Test Token', $tokens['unresolved'][0]['token']['name']);
        self::assertSame('10000000-0000-0000-0000-000000000022', $tokens['unresolved'][0]['token']['scryfallId']);
    }

    public function testAuthoritativeDeckEditingEndpoints(): void
    {
        $token = $this->registerAndLogin('editor@example.test', 'Editor');
        $otherToken = $this->registerAndLogin('outsider@example.test', 'Outsider');
        $commanderA = $this->seedCard('00000000-0000-0000-0000-000000000101', 'Commander A', [
            'type_line' => 'Legendary Creature',
            'set' => 'tst',
            'collector_number' => '10',
        ]);
        $commanderB = $this->seedCard('00000000-0000-0000-0000-000000000102', 'Commander B', [
            'type_line' => 'Legendary Creature',
            'set' => 'tst',
            'collector_number' => '11',
        ]);
        $solRing = $this->seedCard('00000000-0000-0000-0000-000000000103', 'Sol Ring', [
            'set' => 'tst',
            'collector_number' => '1',
        ]);
        $island = $this->seedCard('00000000-0000-0000-0000-000000000104', 'Island', [
            'type_line' => 'Basic Land - Island',
            'set' => 'tst',
            'collector_number' => '2',
        ]);
        $this->seedCard('00000000-0000-0000-0000-000000000105', 'Ambiguous Card', [
            'set' => 'a01',
            'collector_number' => '1',
        ]);
        $this->seedCard('00000000-0000-0000-0000-000000000106', 'Ambiguous Card', [
            'set' => 'a02',
            'collector_number' => '1',
        ]);

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Quick Deck',
            'cards' => [
                ['setCode' => 'tst', 'collectorNumber' => '1', 'quantity' => 2],
                ['name' => 'Missing Card', 'quantity' => 1],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $quick = $this->jsonResponse();
        self::assertSame(['Missing Card'], $quick['missing']);
        self::assertCount(1, $quick['missingCards']);
        $deckId = (string) $quick['deck']['id'];
        self::assertSame(2, $quick['deck']['cards'][0]['quantity']);
        $solRingDeckCardId = (string) $quick['deck']['cards'][0]['id'];

        $this->jsonRequest('POST', '/decks/'.$deckId.'/cards', [
            'setCode' => 'tst',
            'collectorNumber' => '2',
            'quantity' => 3,
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $deck = $this->jsonResponse()['deck'];
        $islandLine = $this->lineByScryfallId($deck['cards'], $island->scryfallId(), 'main');
        self::assertSame(3, $islandLine['quantity']);

        $this->jsonRequest('POST', '/decks/'.$deckId.'/cards', [
            'name' => 'Ambiguous Card',
        ], $token);
        self::assertResponseStatusCodeSame(409);
        self::assertCount(2, $this->jsonResponse()['matches']);

        $this->jsonRequest('PUT', '/decks/'.$deckId.'/commanders', [
            'cards' => [
                ['scryfallId' => $solRing->scryfallId()],
                ['scryfallId' => $commanderA->scryfallId()],
            ],
        ], $token);
        self::assertResponseIsSuccessful();
        $deck = $this->jsonResponse()['deck'];
        self::assertCount(2, $deck['commanders']);
        self::assertArrayNotHasKey('commander', $deck);
        self::assertSame(1, $this->lineByScryfallId($deck['cards'], $solRing->scryfallId(), 'main')['quantity']);
        self::assertSame(1, $this->lineByScryfallId($deck['cards'], $solRing->scryfallId(), 'commander')['quantity']);
        self::assertSame(1, $this->lineByScryfallId($deck['cards'], $commanderA->scryfallId(), 'commander')['quantity']);

        $this->jsonRequest('PUT', '/decks/'.$deckId.'/commanders', [
            'cards' => [
                ['scryfallId' => $commanderB->scryfallId()],
            ],
        ], $token);
        self::assertResponseIsSuccessful();
        $deck = $this->jsonResponse()['deck'];
        self::assertSame(2, $this->lineByScryfallId($deck['cards'], $solRing->scryfallId(), 'main')['quantity']);
        self::assertSame(1, $this->lineByScryfallId($deck['cards'], $commanderA->scryfallId(), 'main')['quantity']);
        self::assertSame(1, $this->lineByScryfallId($deck['cards'], $commanderB->scryfallId(), 'commander')['quantity']);

        $this->jsonRequest('GET', '/decks', token: $token);
        self::assertResponseIsSuccessful();
        $listedDeck = $this->deckById($this->jsonResponse()['data'], $deckId);
        self::assertCount(1, $listedDeck['commanders']);
        self::assertSame($commanderB->scryfallId(), $listedDeck['commanders'][0]['scryfallId']);
        self::assertArrayNotHasKey('commander', $listedDeck);

        $islandLine = $this->lineByScryfallId($deck['cards'], $island->scryfallId(), 'main');
        $this->jsonRequest('PATCH', '/decks/'.$deckId.'/cards', [
            'cards' => [
                ['deckCardId' => $solRingDeckCardId, 'quantity' => 4],
                ['deckCardId' => $islandLine['id'], 'quantity' => 0],
            ],
        ], $token);
        self::assertResponseIsSuccessful();
        $deck = $this->jsonResponse()['deck'];
        self::assertSame(4, $this->lineByScryfallId($deck['cards'], $solRing->scryfallId(), 'main')['quantity']);
        self::assertNull($this->lineByScryfallIdOrNull($deck['cards'], $island->scryfallId(), 'main'));

        $this->jsonRequest('PUT', '/decks/'.$deckId.'/commanders', [
            'cards' => [
                ['scryfallId' => $commanderA->scryfallId()],
                ['scryfallId' => $commanderB->scryfallId()],
                ['scryfallId' => $solRing->scryfallId()],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(400);

        $this->jsonRequest('PATCH', '/decks/'.$deckId.'/cards', ['cards' => []], $otherToken);
        self::assertResponseStatusCodeSame(404);

        $this->jsonRequest('PUT', '/decks/'.$deckId.'/commanders', ['cards' => []], $otherToken);
        self::assertResponseStatusCodeSame(404);

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Outsider Folder',
            'folderId' => '00000000-0000-0000-0000-000000000000',
        ], $otherToken);
        self::assertResponseStatusCodeSame(404);
    }

    public function testDeckCardPrintVersionCanBeListedAndSelected(): void
    {
        $token = $this->registerAndLogin('prints@example.test', 'Prints');
        $firstPrint = $this->seedCard('00000000-0000-0000-0000-000000000201', 'Sol Ring', [
            'set' => 'one',
            'collector_number' => '1',
            'lang' => 'en',
        ]);
        $secondPrint = $this->seedCard('00000000-0000-0000-0000-000000000202', 'Sol Ring', [
            'set' => 'two',
            'collector_number' => '2',
            'lang' => 'es',
            'printed_name' => 'Anillo solar',
        ]);
        $placeholderPreferredPrint = $this->seedCard('00000000-0000-0000-0000-000000000206', 'Sol Ring', [
            'set' => 'five',
            'collector_number' => '5',
            'lang' => 'es',
            'printed_name' => 'Anillo solar',
            'image_status' => 'placeholder',
        ]);
        $thirdPrint = $this->seedCard('00000000-0000-0000-0000-000000000204', 'Sol Ring', [
            'set' => 'three',
            'collector_number' => '3',
            'lang' => 'pt',
        ]);
        $commonLanguagePrint = $this->seedCard('00000000-0000-0000-0000-000000000205', 'Sol Ring', [
            'set' => 'four',
            'collector_number' => '4',
            'lang' => 'ph',
        ]);
        $differentCard = $this->seedCard('00000000-0000-0000-0000-000000000203', 'Arcane Signet', [
            'set' => 'one',
            'collector_number' => '3',
        ]);

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Prints',
            'cards' => [
                ['scryfallId' => $firstPrint->scryfallId(), 'quantity' => 2],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $deck = $this->jsonResponse()['deck'];
        $deckId = (string) $deck['id'];
        $deckCardId = (string) $deck['cards'][0]['id'];

        $this->jsonRequest('PATCH', '/me', ['cardLanguage' => 'es'], $token);
        self::assertResponseIsSuccessful();

        $this->jsonRequest('GET', '/decks/'.$deckId.'/cards/'.$deckCardId.'/printings', token: $token);
        self::assertResponseIsSuccessful();
        $printings = $this->jsonResponse()['data'];
        self::assertEqualsCanonicalizing(
            [$secondPrint->scryfallId(), $commonLanguagePrint->scryfallId()],
            array_column($printings, 'scryfallId'),
        );
        self::assertNotContains($placeholderPreferredPrint->scryfallId(), array_column($printings, 'scryfallId'));

        $this->jsonRequest('PATCH', '/me', ['cardLanguage' => 'de'], $token);
        self::assertResponseIsSuccessful();

        $this->jsonRequest('GET', '/decks/'.$deckId.'/cards/'.$deckCardId.'/printings', token: $token);
        self::assertResponseIsSuccessful();
        $printings = $this->jsonResponse()['data'];
        self::assertEqualsCanonicalizing(
            [$firstPrint->scryfallId(), $commonLanguagePrint->scryfallId()],
            array_column($printings, 'scryfallId'),
        );
        self::assertNotContains($thirdPrint->scryfallId(), array_column($printings, 'scryfallId'));
        self::assertNotContains($differentCard->scryfallId(), array_column($printings, 'scryfallId'));

        $this->jsonRequest('PATCH', '/decks/'.$deckId.'/cards/'.$deckCardId.'/printing', [
            'scryfallId' => $secondPrint->scryfallId(),
        ], $token);
        self::assertResponseIsSuccessful();
        $updatedLine = $this->jsonResponse()['deck']['cards'][0];
        self::assertSame($deckCardId, $updatedLine['id']);
        self::assertSame(2, $updatedLine['quantity']);
        self::assertSame($secondPrint->scryfallId(), $updatedLine['card']['scryfallId']);

        $this->jsonRequest('PATCH', '/decks/'.$deckId.'/cards/'.$deckCardId.'/printing', [
            'scryfallId' => $differentCard->scryfallId(),
        ], $token);
        self::assertResponseStatusCodeSame(422);
    }

    public function testDeckCardPrintVersionsFallbackToEnglishWhenPreferredImagesAreUnavailable(): void
    {
        $token = $this->registerAndLogin('placeholder-prints@example.test', 'Placeholder Prints');
        $englishPrint = $this->seedCard('00000000-0000-0000-0000-000000000207', 'Placeholder Ring', [
            'set' => 'one',
            'collector_number' => '1',
            'lang' => 'en',
            'image_status' => 'highres_scan',
        ]);
        $placeholderPrint = $this->seedCard('00000000-0000-0000-0000-000000000208', 'Placeholder Ring', [
            'set' => 'two',
            'collector_number' => '2',
            'lang' => 'es',
            'printed_name' => 'Anillo placeholder',
            'image_status' => 'placeholder',
        ]);

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Placeholder Prints',
            'cards' => [
                ['scryfallId' => $englishPrint->scryfallId(), 'quantity' => 1],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $deck = $this->jsonResponse()['deck'];
        $deckId = (string) $deck['id'];
        $deckCardId = (string) $deck['cards'][0]['id'];

        $this->jsonRequest('PATCH', '/me', ['cardLanguage' => 'es'], $token);
        self::assertResponseIsSuccessful();

        $this->jsonRequest('GET', '/decks/'.$deckId.'/cards/'.$deckCardId.'/printings', token: $token);
        self::assertResponseIsSuccessful();
        $printings = $this->jsonResponse()['data'];

        self::assertSame([$englishPrint->scryfallId()], array_column($printings, 'scryfallId'));
        self::assertNotContains($placeholderPrint->scryfallId(), array_column($printings, 'scryfallId'));
    }

    public function testDeckCardPrintVersionsDoNotFallbackWhenPreferredLanguageIsEnglish(): void
    {
        $token = $this->registerAndLogin('english-prints@example.test', 'English Prints');
        $firstPrint = $this->seedCard('00000000-0000-0000-0000-000000000211', 'Language Locked', [
            'set' => 'one',
            'collector_number' => '1',
            'lang' => 'es',
            'printed_name' => 'Bloqueado por idioma',
        ]);
        $secondPrint = $this->seedCard('00000000-0000-0000-0000-000000000212', 'Language Locked', [
            'set' => 'two',
            'collector_number' => '2',
            'lang' => 'pt',
        ]);
        $commonLanguagePrint = $this->seedCard('00000000-0000-0000-0000-000000000213', 'Language Locked', [
            'set' => 'three',
            'collector_number' => '3',
            'lang' => 'ph',
        ]);

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'English Prints',
            'cards' => [
                ['scryfallId' => $firstPrint->scryfallId(), 'quantity' => 1],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);
        $deck = $this->jsonResponse()['deck'];
        $deckId = (string) $deck['id'];
        $deckCardId = (string) $deck['cards'][0]['id'];

        $this->jsonRequest('PATCH', '/me', ['cardLanguage' => 'en'], $token);
        self::assertResponseIsSuccessful();

        $this->jsonRequest('GET', '/decks/'.$deckId.'/cards/'.$deckCardId.'/printings', token: $token);
        self::assertResponseIsSuccessful();
        $printings = $this->jsonResponse()['data'];

        self::assertSame([$commonLanguagePrint->scryfallId()], array_column($printings, 'scryfallId'));
        self::assertNotContains($firstPrint->scryfallId(), array_column($printings, 'scryfallId'));
        self::assertNotContains($secondPrint->scryfallId(), array_column($printings, 'scryfallId'));
    }

    public function testDeckCreateRejectsUnknownFormat(): void
    {
        $token = $this->registerAndLogin('invalid-format-deck@example.test', 'Invalid Format');

        $this->jsonRequest('POST', '/decks', ['name' => 'Bad Format', 'format' => 'modern'], $token);

        self::assertResponseStatusCodeSame(400);
        self::assertSame('Deck format is invalid.', $this->jsonResponse()['error']);
    }

    public function testDeckPayloadLocalizesEveryCommanderAndKeepsLegacyCommanderAlias(): void
    {
        $token = $this->registerAndLogin('deck-commanders-localized@example.test', 'Deck Commanders');
        $this->jsonRequest('PATCH', '/me', ['cardLanguage' => 'es'], $token);
        self::assertResponseIsSuccessful();

        $firstCommander = $this->seedCard('40000000-0000-0000-0000-000000000001', 'First Partner', [
            'type_line' => 'Legendary Creature - Human Scout',
            'set' => 'tst',
            'collector_number' => '1',
        ]);
        $secondCommander = $this->seedCard('40000000-0000-0000-0000-000000000002', 'Second Partner', [
            'type_line' => 'Legendary Creature - Human Scout',
            'set' => 'tst',
            'collector_number' => '2',
        ]);
        $this->seedLocalizedPrintLocale(
            $firstCommander->scryfallId(),
            'First Partner',
            'es',
            'Primer socio',
            ['art_crop' => 'https://cards.scryfall.io/art_crop/front/first-partner-es.jpg'],
        );
        $this->seedLocalizedPrintLocale(
            $secondCommander->scryfallId(),
            'Second Partner',
            'es',
            'Segundo socio',
            ['art_crop' => 'https://cards.scryfall.io/art_crop/front/second-partner-es.jpg'],
        );

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Localized Partners',
            'cards' => [
                ['scryfallId' => $firstCommander->scryfallId(), 'quantity' => 1, 'section' => 'commander'],
                ['scryfallId' => $secondCommander->scryfallId(), 'quantity' => 1, 'section' => 'commander'],
            ],
        ], $token);
        self::assertResponseStatusCodeSame(201);

        $deck = $this->jsonResponse()['deck'];
        self::assertCount(2, $deck['commanders']);
        self::assertSame('Primer socio', $deck['commanders'][0]['printedName']);
        self::assertSame('Segundo socio', $deck['commanders'][1]['printedName']);
        self::assertSame('https://cards.scryfall.io/art_crop/front/first-partner-es.jpg', $deck['commanders'][0]['imageUris']['art_crop'] ?? null);
        self::assertSame('https://cards.scryfall.io/art_crop/front/second-partner-es.jpg', $deck['commanders'][1]['imageUris']['art_crop'] ?? null);
        self::assertArrayNotHasKey('commander', $deck);
    }

    public function testDeckPayloadKeepsCanonicalTypeLinesWhenCardLanguageIsLocalized(): void
    {
        $token = $this->registerAndLogin('deck-type-line-canonical@example.test', 'Deck Type Line');
        $this->jsonRequest('PATCH', '/me', ['cardLanguage' => 'es'], $token);
        self::assertResponseIsSuccessful();

        $arcaneSignet = $this->seedCard('41000000-0000-0000-0000-000000000001', 'Arcane Signet', [
            'type_line' => 'Artifact',
            'set' => 'tst',
            'collector_number' => '1',
        ]);
        $this->seedLocalizedPrintLocale(
            $arcaneSignet->scryfallId(),
            'Arcane Signet',
            'es',
            'Sello arcano',
            ['art_crop' => 'https://cards.scryfall.io/art_crop/front/arcane-signet-es.jpg'],
            'Artefacto',
        );

        $this->jsonRequest('POST', '/decks/quick-build', [
            'name' => 'Canonical Types',
            'cards' => array_map(
                static fn (string $section): array => ['scryfallId' => $arcaneSignet->scryfallId(), 'quantity' => 1, 'section' => $section],
                ['commander', 'main', 'sideboard', 'maybeboard'],
            ),
        ], $token);
        self::assertResponseStatusCodeSame(201);

        $deck = $this->jsonResponse()['deck'];
        $deckId = (string) $deck['id'];
        self::assertSame('Sello arcano', $deck['cards'][0]['card']['printedName']);
        self::assertSame('Artifact', $deck['cards'][0]['card']['typeLine']);

        $this->jsonRequest('GET', '/decks/'.$deckId.'/sections', token: $token);
        self::assertResponseIsSuccessful();
        $sections = $this->jsonResponse()['sections'];
        foreach (['commander', 'main', 'sideboard', 'maybeboard'] as $section) {
            self::assertCount(1, $sections[$section]);
            self::assertSame('Sello arcano', $sections[$section][0]['card']['printedName']);
            self::assertSame('Artifact', $sections[$section][0]['card']['typeLine']);
            self::assertSame($arcaneSignet->scryfallId(), $sections[$section][0]['card']['scryfallId']);
            self::assertSame($section, $sections[$section][0]['section']);
        }
    }

    public function testDecklistImportSelectsPersistedPrintsByUserLanguage(): void
    {
        $token = $this->registerAndLogin('language-import@example.test', 'Language Import');
        $this->jsonRequest('PATCH', '/me', ['cardLanguage' => 'es'], $token);
        self::assertResponseIsSuccessful();

        $solRingSpanishA = $this->seedCard('10000000-0000-0000-0000-000000000001', 'Sol Ring', [
            'set' => 'esa',
            'collector_number' => '1',
            'lang' => 'es',
            'printed_name' => 'Anillo solar',
        ]);
        $solRingSpanishB = $this->seedCard('10000000-0000-0000-0000-000000000002', 'Sol Ring', [
            'set' => 'esb',
            'collector_number' => '2',
            'lang' => 'es',
            'printed_name' => 'Anillo solar',
        ]);
        $this->seedCard('10000000-0000-0000-0000-000000000003', 'Sol Ring', [
            'set' => 'eng',
            'collector_number' => '3',
            'lang' => 'en',
        ]);
        $darkRitualEnglish = $this->seedCard('10000000-0000-0000-0000-000000000004', 'Dark Ritual', [
            'set' => 'eng',
            'collector_number' => '4',
            'lang' => 'en',
        ]);
        $this->seedCard('10000000-0000-0000-0000-000000000005', 'Dark Ritual', [
            'set' => 'ptg',
            'collector_number' => '5',
            'lang' => 'pt',
            'printed_name' => 'Ritual Sombrio',
        ]);
        $arcaneSignetSpanish = $this->seedCard('10000000-0000-0000-0000-000000000006', 'Arcane Signet', [
            'set' => 'esp',
            'collector_number' => '6',
            'lang' => 'es',
            'printed_name' => 'Sello arcano',
        ]);
        $this->seedCard('10000000-0000-0000-0000-000000000007', 'Arcane Signet', [
            'set' => 'frc',
            'collector_number' => '9',
            'lang' => 'fr',
            'printed_name' => 'Cachet arcanique',
        ]);
        $this->seedCard('10000000-0000-0000-0000-000000000008', 'Mana Vault', [
            'set' => 'frv',
            'collector_number' => '10',
            'lang' => 'fr',
            'printed_name' => 'Coffre de mana',
        ]);
        $this->seedCard('10000000-0000-0000-0000-000000000009', 'Mana Vault', [
            'set' => 'ptv',
            'collector_number' => '11',
            'lang' => 'pt',
            'printed_name' => 'Cofre de mana',
        ]);

        $this->jsonRequest('POST', '/decks', ['name' => 'Language Import'], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('POST', '/decks/'.$deckId.'/import', [
            'decklist' => <<<TXT
Deck
1x Sol Ring
1x Dark Ritual
1x Arcane Signet (FRC) 9
1x Mana Vault
TXT,
        ], $token);
        self::assertResponseIsSuccessful();
        $response = $this->jsonResponse();
        self::assertSame(['Mana Vault'], $response['missing']);
        self::assertCount(1, $response['missingCards']);
        self::assertSame(4, $response['summary']['totalCards']);
        self::assertSame(3, $response['summary']['resolvedCards']);
        self::assertSame(3, $response['summary']['importedCards']);
        self::assertSame(1, $response['summary']['missingCards']);

        $storedDeck = $this->storedDeck($deckId);
        self::assertCount(3, $storedDeck->cards());
        self::assertContains(
            $this->storedDeckCardScryfallId($storedDeck, 'Sol Ring'),
            [$solRingSpanishA->scryfallId(), $solRingSpanishB->scryfallId()],
        );
        self::assertSame($darkRitualEnglish->scryfallId(), $this->storedDeckCardScryfallId($storedDeck, 'Dark Ritual'));
        self::assertSame($arcaneSignetSpanish->scryfallId(), $this->storedDeckCardScryfallId($storedDeck, 'Arcane Signet'));
    }

    public function testDecklistImportInfersHearthhullAsCommander(): void
    {
        $token = $this->registerAndLogin('import-spacecraft@example.test', 'Spacecraft');
        $commander = $this->seedCard('92000000-0000-0000-0000-000000000701', 'Hearthhull, the Worldseed', [
            'type_line' => 'Legendary Artifact - Spacecraft', 'power' => '6', 'toughness' => '7',
            'set' => 'eoe', 'collector_number' => '1', 'color_identity' => ['B', 'R', 'G'],
        ]);
        $this->seedCard('92000000-0000-0000-0000-000000000702', 'Forest', [
            'type_line' => 'Basic Land - Forest', 'set' => 'eoe', 'collector_number' => '2', 'color_identity' => ['G'],
        ]);
        $this->jsonRequest('POST', '/decks', ['name' => 'Hearthhull'], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];
        $this->jsonRequest('POST', '/decks/'.$deckId.'/import', [
            'decklist' => "1 Hearthhull, the Worldseed (EOE) 1\n99 Forest (EOE) 2",
        ], $token);
        self::assertResponseIsSuccessful();
        $response = $this->jsonResponse();
        self::assertSame(1, $response['summary']['commanderCount']);
        self::assertSame(1, $this->lineByScryfallId($response['deck']['cards'], $commander->scryfallId(), 'commander')['quantity']);
        $this->jsonRequest('POST', '/decks/'.$deckId.'/validate-commander', [], $token);
        self::assertResponseIsSuccessful();
        self::assertTrue($this->jsonResponse()['valid']);
        $this->jsonRequest('POST', '/rooms', ['visibility' => 'private'], $token);
        self::assertResponseStatusCodeSame(201);
        $roomId = $this->jsonResponse()['room']['id'];
        $this->jsonRequest('POST', '/rooms/'.$roomId.'/join', ['deckId' => $deckId], $token);
        self::assertResponseIsSuccessful();
    }

    public function testDecklistImportInfersCommanderFromFirstBoundaryEntryInMoxfieldExports(): void
    {
        $token = $this->registerAndLogin('import-moxfield-first@example.test', 'Import Mox First');
        $commander = $this->seedCard('92000000-0000-0000-0000-000000000001', 'Muldrotha, the Gravetide', [
            'type_line' => 'Legendary Creature - Elemental Avatar',
            'set' => 'fdn',
            'collector_number' => '243',
            'legalities' => ['commander' => 'legal'],
        ]);
        $signet = $this->seedCard('92000000-0000-0000-0000-000000000002', 'Arcane Signet', [
            'type_line' => 'Artifact',
            'set' => 'mkc',
            'collector_number' => '223',
        ]);
        $island = $this->seedCard('92000000-0000-0000-0000-000000000003', 'Island', [
            'type_line' => 'Basic Land - Island',
            'set' => 'tst',
            'collector_number' => '2',
        ]);

        $this->jsonRequest('POST', '/decks', ['name' => 'Moxfield First'], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('POST', '/decks/'.$deckId.'/import', [
            'decklist' => <<<TXT
1 Muldrotha, the Gravetide (FDN) 243
1 Arcane Signet (MKC) 223
98 Island (TST) 2
TXT,
        ], $token);
        self::assertResponseIsSuccessful();

        $response = $this->jsonResponse();
        self::assertSame('moxfield', $response['format']);
        self::assertSame([], $response['missing']);
        self::assertSame(100, $response['summary']['totalCards']);
        self::assertSame(1, $response['summary']['commanderCount']);
        self::assertSame(99, $response['summary']['mainCount']);
        self::assertSame(1, $this->lineByScryfallId($response['deck']['cards'], $commander->scryfallId(), 'commander')['quantity']);
        self::assertNull($this->lineByScryfallIdOrNull($response['deck']['cards'], $commander->scryfallId(), 'main'));
        self::assertSame(1, $this->lineByScryfallId($response['deck']['cards'], $signet->scryfallId(), 'main')['quantity']);
        self::assertSame(98, $this->lineByScryfallId($response['deck']['cards'], $island->scryfallId(), 'main')['quantity']);
    }

    public function testDecklistImportInfersCommanderFromLastBoundaryEntryInMtgoExports(): void
    {
        $token = $this->registerAndLogin('import-mtgo-last@example.test', 'Import MTGO Last');
        $commander = $this->seedCard('93000000-0000-0000-0000-000000000001', 'Muldrotha, the Gravetide', [
            'type_line' => 'Legendary Creature - Elemental Avatar',
            'set' => 'tst',
            'collector_number' => '1',
            'legalities' => ['commander' => 'legal'],
        ]);
        $signet = $this->seedCard('93000000-0000-0000-0000-000000000002', 'Arcane Signet', [
            'type_line' => 'Artifact',
            'set' => 'tst',
            'collector_number' => '2',
        ]);
        $island = $this->seedCard('93000000-0000-0000-0000-000000000003', 'Island', [
            'type_line' => 'Basic Land - Island',
            'set' => 'tst',
            'collector_number' => '3',
        ]);

        $this->jsonRequest('POST', '/decks', ['name' => 'MTGO Last'], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('POST', '/decks/'.$deckId.'/import', [
            'decklist' => <<<TXT
1 Arcane Signet
98 Island
1 Muldrotha, the Gravetide
TXT,
        ], $token);
        self::assertResponseIsSuccessful();

        $response = $this->jsonResponse();
        self::assertSame('plain', $response['format']);
        self::assertSame([], $response['missing']);
        self::assertSame(100, $response['summary']['totalCards']);
        self::assertSame(1, $response['summary']['commanderCount']);
        self::assertSame(99, $response['summary']['mainCount']);
        self::assertSame(1, $this->lineByScryfallId($response['deck']['cards'], $commander->scryfallId(), 'commander')['quantity']);
        self::assertNull($this->lineByScryfallIdOrNull($response['deck']['cards'], $commander->scryfallId(), 'main'));
        self::assertSame(1, $this->lineByScryfallId($response['deck']['cards'], $signet->scryfallId(), 'main')['quantity']);
        self::assertSame(98, $this->lineByScryfallId($response['deck']['cards'], $island->scryfallId(), 'main')['quantity']);
    }

    public function testDecklistImportSupportsCommanderZoneExportsInUserLanguageOrEnglish(): void
    {
        $token = $this->registerAndLogin('import-cz-export@example.test', 'Import CZ Export');
        $this->jsonRequest('PATCH', '/me', ['cardLanguage' => 'es'], $token);
        self::assertResponseIsSuccessful();

        $talrand = $this->seedCard('94000000-0000-0000-0000-000000000001', 'Talrand, Sky Summoner', [
            'type_line' => 'Legendary Creature - Merfolk Wizard',
            'set' => 'tst',
            'collector_number' => '1',
            'legalities' => ['commander' => 'legal'],
        ]);
        $solRing = $this->seedCard('94000000-0000-0000-0000-000000000002', 'Sol Ring', [
            'type_line' => 'Artifact',
            'set' => 'tst',
            'collector_number' => '2',
        ]);
        $counterspell = $this->seedCard('94000000-0000-0000-0000-000000000003', 'Counterspell', [
            'type_line' => 'Instant',
            'set' => 'tst',
            'collector_number' => '3',
        ]);

        $this->seedLocalizedPrintLocale($talrand->scryfallId(), 'Talrand, Sky Summoner', 'es', 'Talrand, invocador celeste');
        $this->seedLocalizedPrintLocale($solRing->scryfallId(), 'Sol Ring', 'es', 'Anillo solar');

        $this->jsonRequest('POST', '/decks', ['name' => 'CZ Export'], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('POST', '/decks/'.$deckId.'/import', [
            'decklist' => <<<TXT
Commander
1 Talrand, invocador celeste

Deck
1 Anillo solar
1 Counterspell
TXT,
        ], $token);
        self::assertResponseIsSuccessful();

        $response = $this->jsonResponse();
        self::assertSame([], $response['missing']);
        self::assertSame(3, $response['summary']['totalCards']);
        self::assertSame(1, $response['summary']['commanderCount']);
        self::assertSame(2, $response['summary']['mainCount']);
        self::assertSame(1, $this->lineByScryfallId($response['deck']['cards'], $talrand->scryfallId(), 'commander')['quantity']);
        self::assertSame(1, $this->lineByScryfallId($response['deck']['cards'], $solRing->scryfallId(), 'main')['quantity']);
        self::assertSame(1, $this->lineByScryfallId($response['deck']['cards'], $counterspell->scryfallId(), 'main')['quantity']);
    }

    public function testDecklistImportResolvesSpanishNamesFromLocalizedPrintTables(): void
    {
        $token = $this->registerAndLogin('localized-import@example.test', 'Localized Import');
        $this->jsonRequest('PATCH', '/me', ['cardLanguage' => 'es'], $token);
        self::assertResponseIsSuccessful();

        $solRing = $this->seedCard('20000000-0000-0000-0000-000000000001', 'Sol Ring', [
            'set' => 'eng',
            'collector_number' => '1',
            'lang' => 'en',
        ]);
        $darkRitual = $this->seedCard('20000000-0000-0000-0000-000000000002', 'Dark Ritual', [
            'set' => 'eng',
            'collector_number' => '2',
            'lang' => 'en',
        ]);
        $island = $this->seedCard('20000000-0000-0000-0000-000000000003', 'Island', [
            'set' => 'eng',
            'collector_number' => '3',
            'lang' => 'en',
        ]);

        $this->seedLocalizedPrintLocale($solRing->scryfallId(), 'Sol Ring', 'es', 'Anillo solar');
        $this->seedLocalizedPrintLocale($darkRitual->scryfallId(), 'Dark Ritual', 'es', 'Ritual oscuro');
        $this->seedLocalizedPrintLocale($island->scryfallId(), 'Island', 'es', 'Isla');

        $this->jsonRequest('POST', '/decks', ['name' => 'Localized Names'], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('POST', '/decks/'.$deckId.'/import', [
            'decklist' => <<<TXT
Deck
\u{FEFF}1x Anillo solar
1x Ritual oscuro
2x Isla
TXT,
        ], $token);
        self::assertResponseIsSuccessful();
        $response = $this->jsonResponse();
        self::assertSame([], $response['missing']);
        self::assertSame(4, $response['summary']['totalCards']);
        self::assertSame(4, $response['summary']['resolvedCards']);
        self::assertSame(4, $response['summary']['importedCards']);
        self::assertSame(0, $response['summary']['missingCards']);

        $storedDeck = $this->storedDeck($deckId);
        self::assertSame($solRing->scryfallId(), $this->storedDeckCardScryfallId($storedDeck, 'Sol Ring'));
        self::assertSame($darkRitual->scryfallId(), $this->storedDeckCardScryfallId($storedDeck, 'Dark Ritual'));
        self::assertSame($island->scryfallId(), $this->storedDeckCardScryfallId($storedDeck, 'Island'));
    }

    public function testDecklistImportSkipsPlaceholderPreferredPrintsAndFallsBackToEnglish(): void
    {
        $token = $this->registerAndLogin('placeholder-import@example.test', 'Placeholder Import');
        $this->jsonRequest('PATCH', '/me', ['cardLanguage' => 'es'], $token);
        self::assertResponseIsSuccessful();

        $arcaneSignetEnglish = $this->seedCard('30000000-0000-0000-0000-000000000001', 'Arcane Signet', [
            'set' => 'eng',
            'collector_number' => '1',
            'lang' => 'en',
            'image_status' => 'highres_scan',
        ]);
        $this->seedCard('30000000-0000-0000-0000-000000000002', 'Arcane Signet', [
            'set' => 'esp',
            'collector_number' => '2',
            'lang' => 'es',
            'printed_name' => 'Sello arcano',
            'image_status' => 'placeholder',
        ]);

        $this->jsonRequest('POST', '/decks', ['name' => 'Placeholder Import'], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('POST', '/decks/'.$deckId.'/import', [
            'decklist' => <<<TXT
Deck
1x Sello arcano
TXT,
        ], $token);
        self::assertResponseIsSuccessful();
        $response = $this->jsonResponse();
        self::assertSame([], $response['missing']);
        self::assertSame(1, $response['summary']['importedCards']);

        $storedDeck = $this->storedDeck($deckId);
        self::assertSame($arcaneSignetEnglish->scryfallId(), $this->storedDeckCardScryfallId($storedDeck, 'Arcane Signet'));
    }

    public function testDecklistImportRemovesBothExplicitSelectedCommandersFromMainDecklist(): void
    {
        $token = $this->registerAndLogin('dual-selected-commanders-import@example.test', 'Dual Commanders');
        $firstCommander = $this->seedCard('50000000-0000-0000-0000-000000000001', 'Birgi, God of Storytelling // Harnfel, Horn of Bounty', [
            'type_line' => 'Legendary Creature // Legendary Artifact',
            'oracle_text' => 'Boast abilities you activate cost {1} less to activate.',
            'set' => 'khm',
            'collector_number' => '123',
        ]);
        $secondCommander = $this->seedCard('50000000-0000-0000-0000-000000000002', 'Krark, the Thumbless', [
            'type_line' => 'Legendary Creature - Goblin Wizard',
            'oracle_text' => 'Whenever you cast an instant or sorcery spell, flip a coin.',
            'set' => 'cmr',
            'collector_number' => '188',
        ]);
        $island = $this->seedCard('50000000-0000-0000-0000-000000000003', 'Island', [
            'type_line' => 'Basic Land - Island',
            'set' => 'tst',
            'collector_number' => '2',
        ]);

        $this->jsonRequest('POST', '/decks', ['name' => 'Dual Cmd Import'], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('POST', '/decks/'.$deckId.'/import', [
            'commanderScryfallIds' => [$firstCommander->scryfallId(), $secondCommander->scryfallId()],
            'decklist' => <<<TXT
Deck
1 Birgi, God of Storytelling // Harnfel, Horn of Bounty
1 Krark, the Thumbless
98 Island (TST) 2
TXT,
        ], $token);
        self::assertResponseIsSuccessful();
        $response = $this->jsonResponse();
        self::assertSame(100, $response['summary']['totalCards']);
        self::assertSame(2, $response['summary']['commanderCount']);
        self::assertSame(98, $response['summary']['mainCount']);
        self::assertSame(1, $this->lineByScryfallId($response['deck']['cards'], $firstCommander->scryfallId(), 'commander')['quantity']);
        self::assertSame(1, $this->lineByScryfallId($response['deck']['cards'], $secondCommander->scryfallId(), 'commander')['quantity']);
        self::assertNull($this->lineByScryfallIdOrNull($response['deck']['cards'], $firstCommander->scryfallId(), 'main'));
        self::assertNull($this->lineByScryfallIdOrNull($response['deck']['cards'], $secondCommander->scryfallId(), 'main'));
        self::assertSame(98, $this->lineByScryfallId($response['deck']['cards'], $island->scryfallId(), 'main')['quantity']);
        self::assertCount(2, $response['deck']['commanders']);
    }

    public function testDecklistImportWithExplicitCommandersKeepsLastLegendaryCardInMainDeck(): void
    {
        $token = $this->registerAndLogin('explicit-commanders-last-legendary@example.test', 'Explicit Commanders');
        $firstCommander = $this->seedCard('50000000-0000-0000-0000-000000000011', 'First Selected Commander', [
            'type_line' => 'Legendary Creature - Human Wizard',
            'set' => 'tst',
            'collector_number' => '11',
        ]);
        $secondCommander = $this->seedCard('50000000-0000-0000-0000-000000000012', 'Second Selected Commander', [
            'type_line' => 'Legendary Creature - Human Warrior',
            'set' => 'tst',
            'collector_number' => '12',
        ]);
        $solRing = $this->seedCard('50000000-0000-0000-0000-000000000013', 'Sol Ring', [
            'type_line' => 'Artifact',
            'set' => 'tst',
            'collector_number' => '13',
        ]);
        $ragavan = $this->seedCard('50000000-0000-0000-0000-000000000014', 'Ragavan, Nimble Pilferer', [
            'type_line' => 'Legendary Creature - Monkey Pirate',
            'set' => 'tst',
            'collector_number' => '14',
        ]);

        $this->jsonRequest('POST', '/decks', ['name' => 'Keep Last Legend'], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('POST', '/decks/'.$deckId.'/import', [
            'commanderScryfallIds' => [$firstCommander->scryfallId(), $secondCommander->scryfallId()],
            'decklist' => "1 Sol Ring\n1 Ragavan, Nimble Pilferer",
        ], $token);
        self::assertResponseIsSuccessful();

        $response = $this->jsonResponse();
        self::assertSame([], $response['missing']);
        self::assertSame(2, $response['summary']['parsedCards']);
        self::assertSame(4, $response['summary']['totalCards']);
        self::assertSame(2, $response['summary']['mainCount']);
        self::assertSame(2, $response['summary']['commanderCount']);
        self::assertSame(1, $this->lineByScryfallId($response['deck']['cards'], $solRing->scryfallId(), 'main')['quantity']);
        self::assertSame(1, $this->lineByScryfallId($response['deck']['cards'], $ragavan->scryfallId(), 'main')['quantity']);
        self::assertCount(2, $response['deck']['commanders']);
    }

    public function testDecklistImportReportsExplicitCommanderSelectionConflict(): void
    {
        $token = $this->registerAndLogin('explicit-commanders-conflict@example.test', 'Commander Conflict');
        $selectedCommander = $this->seedCard('50000000-0000-0000-0000-000000000021', 'Selected Commander', [
            'type_line' => 'Legendary Creature - Human Wizard',
            'set' => 'tst',
            'collector_number' => '21',
        ]);
        $this->seedCard('50000000-0000-0000-0000-000000000022', 'Decklist Commander', [
            'type_line' => 'Legendary Creature - Human Warrior',
            'set' => 'tst',
            'collector_number' => '22',
        ]);

        $this->jsonRequest('POST', '/decks', ['name' => 'Cmdr Conflict'], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('POST', '/decks/'.$deckId.'/import', [
            'commanderScryfallIds' => [$selectedCommander->scryfallId()],
            'decklist' => "Commander\n1 Decklist Commander",
        ], $token);
        self::assertResponseStatusCodeSame(400);
        self::assertSame(
            'Selected commanders do not match the decklist commander section: Decklist Commander. Update the selection or the decklist and import again.',
            $this->jsonResponse()['error'],
        );
    }

    public function testDecklistImportMatchesExplicitSelectedCommanderAcrossPreferredLanguagePrints(): void
    {
        $token = $this->registerAndLogin('selected-commander-language-print@example.test', 'Commander Lang');
        $this->jsonRequest('PATCH', '/me', ['cardLanguage' => 'de'], $token);
        self::assertResponseIsSuccessful();

        $selectedCommander = $this->seedCard('60000000-0000-0000-0000-000000000001', 'Derevi, Empyrial Tactician', [
            'type_line' => 'Legendary Creature - Bird Wizard',
            'oracle_text' => 'Flying',
            'set' => 'oc13',
            'collector_number' => '186',
            'lang' => 'en',
        ]);
        $preferredLanguagePrint = $this->seedCard('60000000-0000-0000-0000-000000000002', 'Derevi, Empyrial Tactician', [
            'type_line' => 'Legendary Creature - Bird Wizard',
            'oracle_text' => 'Flying',
            'set' => 'c13',
            'collector_number' => '186',
            'lang' => 'de',
            'printed_name' => 'Derevi, Himmlische Taktikerin',
        ]);
        $island = $this->seedCard('60000000-0000-0000-0000-000000000003', 'Island', [
            'type_line' => 'Basic Land - Island',
            'set' => 'tst',
            'collector_number' => '2',
        ]);

        $this->jsonRequest('POST', '/decks', ['name' => 'Derevi Print'], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('POST', '/decks/'.$deckId.'/import', [
            'commanderScryfallIds' => [$selectedCommander->scryfallId()],
            'decklist' => <<<TXT
Deck
1 Derevi, Empyrial Tactician
99 Island (TST) 2
TXT,
        ], $token);
        self::assertResponseIsSuccessful();

        $response = $this->jsonResponse();
        self::assertSame(1, $response['summary']['commanderCount']);
        self::assertSame(99, $response['summary']['mainCount']);
        self::assertSame(1, $this->lineByScryfallId($response['deck']['cards'], $selectedCommander->scryfallId(), 'commander')['quantity']);
        self::assertNull($this->lineByScryfallIdOrNull($response['deck']['cards'], $selectedCommander->scryfallId(), 'main'));
        self::assertNull($this->lineByScryfallIdOrNull($response['deck']['cards'], $preferredLanguagePrint->scryfallId(), 'main'));
        self::assertSame(99, $this->lineByScryfallId($response['deck']['cards'], $island->scryfallId(), 'main')['quantity']);
    }

    public function testDecklistImportMatchesExplicitSelectedCommanderAcrossPrintedNames(): void
    {
        $token = $this->registerAndLogin('selected-commander-printed-name@example.test', 'Commander Print');
        $selectedCommander = $this->seedCard('70000000-0000-0000-0000-000000000001', 'Lucille, Barbed Bat', [
            'type_line' => 'Legendary Creature - Human Rogue',
            'oracle_text' => 'Menace',
            'set' => 'slx',
            'collector_number' => '1',
            'lang' => 'en',
            'printed_name' => 'Negan, the Cold-Blooded',
        ]);
        $island = $this->seedCard('70000000-0000-0000-0000-000000000002', 'Island', [
            'type_line' => 'Basic Land - Island',
            'set' => 'tst',
            'collector_number' => '2',
        ]);

        $this->jsonRequest('POST', '/decks', ['name' => 'Printed Cmd'], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('POST', '/decks/'.$deckId.'/import', [
            'commanderScryfallIds' => [$selectedCommander->scryfallId()],
            'decklist' => <<<TXT
Deck
1 Negan, the Cold-Blooded
99 Island (TST) 2
TXT,
        ], $token);
        self::assertResponseIsSuccessful();

        $response = $this->jsonResponse();
        self::assertSame(1, $response['summary']['commanderCount']);
        self::assertSame(99, $response['summary']['mainCount']);
        self::assertSame(1, $this->lineByScryfallId($response['deck']['cards'], $selectedCommander->scryfallId(), 'commander')['quantity']);
        self::assertNull($this->lineByScryfallIdOrNull($response['deck']['cards'], $selectedCommander->scryfallId(), 'main'));
        self::assertSame(99, $this->lineByScryfallId($response['deck']['cards'], $island->scryfallId(), 'main')['quantity']);
    }

    public function testDecklistImportIgnoresNonCommanderLegalArtVariantsWhenResolvingCards(): void
    {
        $token = $this->registerAndLogin('import-legal-candidates-only@example.test', 'Legal Import');
        $legalBirgi = $this->seedCard('80000000-0000-0000-0000-000000000001', 'Birgi, God of Storytelling // Harnfel, Horn of Bounty', [
            'type_line' => 'Legendary Creature // Legendary Artifact',
            'oracle_text' => 'Boast abilities you activate cost {1} less to activate.',
            'set' => 'khm',
            'collector_number' => '123',
            'lang' => 'en',
            'legalities' => ['commander' => 'legal'],
        ]);
        $illegalArtVariant = $this->seedCard('80000000-0000-0000-0000-000000000002', 'Birgi, God of Storytelling // Harnfel, Horn of Bounty', [
            'type_line' => 'Card // Card',
            'oracle_text' => '',
            'set' => 'akhm',
            'collector_number' => '31',
            'lang' => 'en',
        ]);
        $this->entityManager->getConnection()->executeStatement(
            "UPDATE card SET commander_legal = false, legalities = :legalities WHERE scryfall_id = :scryfallId",
            [
                'legalities' => json_encode(['commander' => 'not_legal'], JSON_THROW_ON_ERROR),
                'scryfallId' => $illegalArtVariant->scryfallId(),
            ],
        );
        $island = $this->seedCard('80000000-0000-0000-0000-000000000003', 'Island', [
            'type_line' => 'Basic Land - Island',
            'set' => 'tst',
            'collector_number' => '2',
        ]);

        $this->jsonRequest('POST', '/decks', ['name' => 'Legal Only'], $token);
        self::assertResponseStatusCodeSame(201);
        $deckId = (string) $this->jsonResponse()['deck']['id'];

        $this->jsonRequest('POST', '/decks/'.$deckId.'/import', [
            'decklist' => <<<TXT
Deck
1 Birgi, God of Storytelling
99 Island (TST) 2
TXT,
        ], $token);
        self::assertResponseIsSuccessful();

        $response = $this->jsonResponse();
        self::assertSame([], $response['missing']);
        self::assertSame($legalBirgi->scryfallId(), $this->lineByScryfallId($response['deck']['cards'], $legalBirgi->scryfallId(), 'main')['card']['scryfallId']);
        self::assertNull($this->lineByScryfallIdOrNull($response['deck']['cards'], $illegalArtVariant->scryfallId(), 'main'));
        self::assertSame(99, $this->lineByScryfallId($response['deck']['cards'], $island->scryfallId(), 'main')['quantity']);
    }

    private function lineByScryfallId(array $cards, string $scryfallId, string $section): array
    {
        $line = $this->lineByScryfallIdOrNull($cards, $scryfallId, $section);
        self::assertIsArray($line);

        return $line;
    }

    private function insertBracketAnalysisProfile(Card $card, array $overrides = []): void
    {
        $profile = array_replace([
            'name' => $card->name(),
            'mana_cost' => $card->manaCost(),
            'mana_value' => 1.0,
            'type_line' => $card->typeLine(),
            'colors' => [],
            'color_identity' => [],
            'produced_mana' => [],
            'keywords' => [],
            'commander_legal' => true,
            'commander_banned' => false,
            'can_be_commander' => false,
            'is_land' => false,
            'is_creature' => false,
            'is_artifact' => false,
            'is_enchantment' => false,
            'is_instant' => str_contains(mb_strtolower($card->typeLine()), 'instant'),
            'is_sorcery' => str_contains(mb_strtolower($card->typeLine()), 'sorcery'),
            'is_planeswalker' => false,
            'is_battle' => false,
            'is_legendary' => false,
            'edhrec_rank' => null,
            'is_game_changer' => false,
            'roles' => [],
            'subroles' => [],
            'role_scores' => [],
            'condition_keys' => [],
            'archetype_weights' => [],
            'power_flags' => [],
            'is_fast_mana' => false,
            'is_free_interaction' => false,
            'is_efficient_tutor' => false,
            'is_cedh_staple' => false,
            'analysis_hash' => 'test-bracket-profile',
        ], $overrides);

        $this->entityManager->getConnection()->executeStatement(
            <<<'SQL'
INSERT INTO card_analysis_profile (
    oracle_id,
    name,
    normalized_name,
    mana_cost,
    mana_value,
    type_line,
    colors,
    color_identity,
    produced_mana,
    keywords,
    commander_legal,
    commander_banned,
    can_be_commander,
    is_land,
    is_creature,
    is_artifact,
    is_enchantment,
    is_instant,
    is_sorcery,
    is_planeswalker,
    is_battle,
    is_legendary,
    edhrec_rank,
    is_game_changer,
    roles,
    subroles,
    role_scores,
    condition_keys,
    archetype_weights,
    power_flags,
    is_fast_mana,
    is_free_interaction,
    is_efficient_tutor,
    is_cedh_staple,
    analysis_hash,
    updated_at
) VALUES (
    :oracle_id,
    :name,
    :normalized_name,
    :mana_cost,
    :mana_value,
    :type_line,
    :colors,
    :color_identity,
    :produced_mana,
    :keywords,
    :commander_legal,
    :commander_banned,
    :can_be_commander,
    :is_land,
    :is_creature,
    :is_artifact,
    :is_enchantment,
    :is_instant,
    :is_sorcery,
    :is_planeswalker,
    :is_battle,
    :is_legendary,
    :edhrec_rank,
    :is_game_changer,
    :roles,
    :subroles,
    :role_scores,
    :condition_keys,
    :archetype_weights,
    :power_flags,
    :is_fast_mana,
    :is_free_interaction,
    :is_efficient_tutor,
    :is_cedh_staple,
    :analysis_hash,
    NOW()
)
ON CONFLICT (oracle_id) DO UPDATE SET
    name = EXCLUDED.name,
    normalized_name = EXCLUDED.normalized_name,
    commander_legal = EXCLUDED.commander_legal,
    commander_banned = EXCLUDED.commander_banned,
    is_game_changer = EXCLUDED.is_game_changer,
    roles = EXCLUDED.roles,
    subroles = EXCLUDED.subroles,
    power_flags = EXCLUDED.power_flags,
    is_fast_mana = EXCLUDED.is_fast_mana,
    is_free_interaction = EXCLUDED.is_free_interaction,
    is_efficient_tutor = EXCLUDED.is_efficient_tutor,
    is_cedh_staple = EXCLUDED.is_cedh_staple,
    updated_at = NOW()
SQL,
            [
                'oracle_id' => $card->oracleId() ?? $card->scryfallId(),
                'name' => $profile['name'],
                'normalized_name' => Card::normalizeName((string) $profile['name']),
                'mana_cost' => $profile['mana_cost'],
                'mana_value' => $profile['mana_value'],
                'type_line' => $profile['type_line'],
                'colors' => json_encode($profile['colors'], JSON_THROW_ON_ERROR),
                'color_identity' => json_encode($profile['color_identity'], JSON_THROW_ON_ERROR),
                'produced_mana' => json_encode($profile['produced_mana'], JSON_THROW_ON_ERROR),
                'keywords' => json_encode($profile['keywords'], JSON_THROW_ON_ERROR),
                'commander_legal' => (int) $profile['commander_legal'],
                'commander_banned' => (int) $profile['commander_banned'],
                'can_be_commander' => (int) $profile['can_be_commander'],
                'is_land' => (int) $profile['is_land'],
                'is_creature' => (int) $profile['is_creature'],
                'is_artifact' => (int) $profile['is_artifact'],
                'is_enchantment' => (int) $profile['is_enchantment'],
                'is_instant' => (int) $profile['is_instant'],
                'is_sorcery' => (int) $profile['is_sorcery'],
                'is_planeswalker' => (int) $profile['is_planeswalker'],
                'is_battle' => (int) $profile['is_battle'],
                'is_legendary' => (int) $profile['is_legendary'],
                'edhrec_rank' => $profile['edhrec_rank'],
                'is_game_changer' => (int) $profile['is_game_changer'],
                'roles' => json_encode($profile['roles'], JSON_THROW_ON_ERROR),
                'subroles' => json_encode($profile['subroles'], JSON_THROW_ON_ERROR),
                'role_scores' => json_encode($profile['role_scores'], JSON_THROW_ON_ERROR),
                'condition_keys' => json_encode($profile['condition_keys'], JSON_THROW_ON_ERROR),
                'archetype_weights' => json_encode($profile['archetype_weights'], JSON_THROW_ON_ERROR),
                'power_flags' => json_encode($profile['power_flags'], JSON_THROW_ON_ERROR),
                'is_fast_mana' => (int) $profile['is_fast_mana'],
                'is_free_interaction' => (int) $profile['is_free_interaction'],
                'is_efficient_tutor' => (int) $profile['is_efficient_tutor'],
                'is_cedh_staple' => (int) $profile['is_cedh_staple'],
                'analysis_hash' => $profile['analysis_hash'],
            ],
        );
    }

    private function deckById(array $decks, string $deckId): array
    {
        foreach ($decks as $deck) {
            if (($deck['id'] ?? null) === $deckId) {
                return $deck;
            }
        }

        self::fail('Expected deck was not found.');
    }

    private function lineByScryfallIdOrNull(array $cards, string $scryfallId, string $section): ?array
    {
        foreach ($cards as $line) {
            if (($line['card']['scryfallId'] ?? null) === $scryfallId && ($line['section'] ?? null) === $section) {
                return $line;
            }
        }

        return null;
    }

    private function storedDeck(string $deckId): Deck
    {
        $this->entityManager->clear();
        $deck = $this->entityManager->getRepository(Deck::class)->find($deckId);
        self::assertInstanceOf(Deck::class, $deck);

        return $deck;
    }

    private function assertDeckValidity(string $deckId, bool $expected): void
    {
        $deck = $this->storedDeck($deckId);

        self::assertSame($expected, $deck->isValid());
        self::assertSame($expected, $deck->toArray()['valid']);
    }

    private function storedDeckCardId(string $deckId, string $name, string $section = DeckCard::SECTION_MAIN): string
    {
        return $this->storedDeckCard($deckId, $name, $section)->id();
    }

    private function storedDeckCard(string $deckId, string $name, string $section = DeckCard::SECTION_MAIN): DeckCard
    {
        $deck = $this->storedDeck($deckId);
        foreach ($deck->cards() as $deckCard) {
            if (!$deckCard instanceof DeckCard) {
                continue;
            }

            if ($deckCard->section() === $section && $deckCard->card()->name() === $name) {
                return $deckCard;
            }
        }

        self::fail('Expected stored deck card was not found.');
    }

    private function storedDeckCardScryfallId(Deck $deck, string $name, string $section = DeckCard::SECTION_MAIN): string
    {
        foreach ($deck->cards() as $deckCard) {
            if (!$deckCard instanceof DeckCard) {
                continue;
            }

            if ($deckCard->section() === $section && $deckCard->card()->name() === $name) {
                return $deckCard->card()->scryfallId();
            }
        }

        self::fail('Expected stored deck card was not found.');
    }

    private function seedLocalizedPrintLocale(string $scryfallId, string $defaultName, string $lang, string $printedName, array $imageUris = []): void
    {
        $this->entityManager->getConnection()->executeStatement(
            <<<'SQL'
INSERT INTO card_print_locale (
    print_scryfall_id,
    lang,
    name,
    printed_name,
    mana_cost,
    type_line,
    oracle_text,
    image_uris,
    card_faces,
    image_status,
    updated_at
) VALUES (
    :scryfallId,
    :lang,
    :defaultName,
    :printedName,
    '{1}',
    'Artifact',
    '',
    :imageUris,
    '[]',
    'highres_scan',
    NOW()
)
ON CONFLICT (print_scryfall_id, lang) DO UPDATE SET
    name = EXCLUDED.name,
    printed_name = EXCLUDED.printed_name,
    mana_cost = EXCLUDED.mana_cost,
    type_line = EXCLUDED.type_line,
    oracle_text = EXCLUDED.oracle_text,
    image_uris = EXCLUDED.image_uris,
    card_faces = EXCLUDED.card_faces,
    image_status = EXCLUDED.image_status,
    updated_at = NOW()
SQL,
            [
                'scryfallId' => $scryfallId,
                'lang' => $lang,
                'defaultName' => $defaultName,
                'printedName' => $printedName,
                'imageUris' => json_encode($imageUris, JSON_THROW_ON_ERROR),
            ],
        );
    }

    private function slugSuffix(string $slug): string
    {
        $parts = explode('-', $slug);

        return (string) end($parts);
    }
}
