<?php

namespace App\Tests\Integration;

use App\Application\Card\CardLocalizationService;
use App\Application\Deck\DeckAnalysisSnapshotService;
use App\Application\Deck\OwnedDeckListQuery;
use App\Domain\Deck\Deck;
use App\Domain\Deck\DeckCard;
use App\Domain\User\User;
use App\UI\Http\DecksController;
use Symfony\Component\HttpFoundation\Request;
use App\Infrastructure\Observability\RequestPerformanceContext;
use App\Tests\Integration\Support\OwnedDeckListFixture;
use Doctrine\ORM\EntityManagerInterface;
use Symfony\Bundle\FrameworkBundle\Test\KernelTestCase;

final class OwnedDeckListQueryTest extends KernelTestCase
{
    public function testBracketFilterAppliesBeforePagination(): void
    {
        self::bootKernel();
        $em = static::getContainer()->get(EntityManagerInterface::class);
        $query = static::getContainer()->get(OwnedDeckListQuery::class);
        $db = $em->getConnection();
        try {
            OwnedDeckListFixture::create($em, 4);
            $db->executeStatement('UPDATE deck SET is_valid = TRUE');
            $db->executeStatement(<<<'SQL'
INSERT INTO deck_analysis_snapshot (id, deck_id, deck_hash, options_hash, analyzer_version,
    semantic_data_version, mana_data_version, combo_data_version, rules_version, result_json,
    calculated_at, created_at, updated_at)
SELECT id, id, 'test', 'test', 'test', 'test', 'test', 'test', 'test',
    jsonb_build_object('bracket', jsonb_build_object('bracket', CASE WHEN name = 'Deck 2' THEN 4 ELSE 3 END)),
    updated_at, updated_at, updated_at FROM deck
SQL);
            $first = $query->page(OwnedDeckListFixture::OWNER, limit: 2, filters: ['bracket' => '3', 'sort' => 'name-asc']);
            self::assertSame(['Deck 1', 'Deck 3'], array_column($first['data'], 'name'));
            self::assertNotNull($first['nextCursor']);
            $second = $query->page(OwnedDeckListFixture::OWNER, limit: 2, cursor: $first['nextCursor'], filters: ['bracket' => '3', 'sort' => 'name-asc']);
            self::assertSame(['Deck 4'], array_column($second['data'], 'name'));
            self::assertNull($second['nextCursor']);
            self::assertSame([], $query->page(OwnedDeckListFixture::OWNER, filters: ['bracket' => '5'])['data']);
            $this->expectException(\InvalidArgumentException::class);
            $query->page(OwnedDeckListFixture::OWNER, cursor: $first['nextCursor'], filters: ['bracket' => '4', 'sort' => 'name-asc']);
        } finally {
            OwnedDeckListFixture::drop($em);
        }
    }

    public function testValidDeckShowsFreshBracketWhenMetadataTimestampIsNewerThanSnapshot(): void
    {
        self::bootKernel();
        $em = static::getContainer()->get(EntityManagerInterface::class);
        $query = static::getContainer()->get(OwnedDeckListQuery::class);
        $db = $em->getConnection();
        try {
            OwnedDeckListFixture::create($em, 1);
            $deckId = (string) $db->fetchOne('SELECT id FROM deck LIMIT 1');
            $db->executeStatement('UPDATE deck SET is_valid = TRUE WHERE id = :id', ['id' => $deckId]);
            $em->clear();
            $deck = $em->find(Deck::class, $deckId);
            self::assertInstanceOf(Deck::class, $deck);

            $context = static::getContainer()->get(DeckAnalysisSnapshotService::class)->context($deck, ['view' => 'bracket']);
            $db->executeStatement(<<<'SQL'
INSERT INTO deck_analysis_snapshot (
    id, deck_id, deck_hash, options_hash, analyzer_version, semantic_data_version,
    mana_data_version, combo_data_version, rules_version, result_json,
    calculated_at, created_at, updated_at
)
SELECT :id, deck.id, :deck_hash, :options_hash, :analyzer_version, :semantic_data_version,
    :mana_data_version, :combo_data_version, :rules_version, '{"bracket":{"bracket":4}}'::jsonb,
    deck.updated_at - interval '1 second', deck.updated_at - interval '1 second', deck.updated_at - interval '1 second'
FROM deck WHERE deck.id = :deck_id
SQL, [
                'id' => \Symfony\Component\Uid\Uuid::v7()->toRfc4122(),
                'deck_id' => $deckId,
                ...$context,
            ]);
            // A metadata edit can advance deck.updated_at without changing the
            // deck hash used by the bracket analysis.
            $db->executeStatement("UPDATE deck SET updated_at = updated_at + interval '2 seconds' WHERE id = :id", ['id' => $deckId]);
            $em->clear();

            $page = $query->page(OwnedDeckListFixture::OWNER, limit: 1);

            self::assertSame(['bracket' => 4, 'label' => 'Optimized'], $page['data'][0]['bracket']);
        } finally {
            OwnedDeckListFixture::drop($em);
        }
    }

    public function testPageWorkIsBoundedWithOneHundredThousandDeckCards(): void
    {
        self::bootKernel();
        $em = static::getContainer()->get(EntityManagerInterface::class);
        $query = static::getContainer()->get(OwnedDeckListQuery::class);
        $metrics = static::getContainer()->get(RequestPerformanceContext::class);
        try {
            OwnedDeckListFixture::create($em);
            OwnedDeckListFixture::indexes($em);
            foreach ([1, 10, 100] as $limit) {
                $em->clear();
                $metrics->reset();
                $page = $query->page(OwnedDeckListFixture::OWNER, limit: $limit);
                self::assertCount($limit, $page['data']);
                self::assertSame(3, $metrics->metrics()['query_count']);
                self::assertLessThanOrEqual(2 * $limit + 1, $metrics->metrics()['rows']);
                self::assertArrayNotHasKey(Deck::class, $em->getUnitOfWork()->getIdentityMap());
                self::assertArrayNotHasKey(DeckCard::class, $em->getUnitOfWork()->getIdentityMap());
                foreach ($page['data'] as $deck) {
                    self::assertArrayNotHasKey('cards', $deck);
                    self::assertNull($deck['bracket']);
                    self::assertCount($deck['folderId'] === null ? 0 : 1, $deck['commanders']);
                }
            }
            $expected = $em->getConnection()->fetchFirstColumn('SELECT id FROM deck ORDER BY updated_at DESC, id DESC');
            $seen = [];
            $cursor = null;
            do {
                $page = $query->page(OwnedDeckListFixture::OWNER, limit: 100, cursor: $cursor);
                array_push($seen, ...array_column($page['data'], 'id'));
                $cursor = $page['nextCursor'];
            } while ($cursor !== null);
            self::assertSame($expected, $seen);
            self::assertSame(['data' => [], 'nextCursor' => null], $query->page(OwnedDeckListFixture::OWNER, 'empty', true));
            self::assertSame(['data' => [], 'nextCursor' => null], $query->page('another-owner'));
            foreach ([null, OwnedDeckListFixture::FOLDER] as $folder) {
                $page = $query->page(OwnedDeckListFixture::OWNER, $folder, true);
                self::assertCount(50, $page['data']);
                foreach ($page['data'] as $deck) self::assertSame($folder, $deck['folderId']);
                $second = $query->page(OwnedDeckListFixture::OWNER, $folder, true, cursor: $page['nextCursor']);
                self::assertSame([], array_intersect(array_column($page['data'], 'id'), array_column($second['data'], 'id')));
            }
            // Exercise the controller too: per-deck localization must not
            // reintroduce N+1 queries, even with many different commanders.
            $user = new User('list-load@example.test', 'Load user');
            (new \ReflectionProperty(User::class, 'id'))->setValue($user, OwnedDeckListFixture::OWNER);
            foreach ([10, 100] as $limit) {
                $metrics->reset();
                $response = static::getContainer()->get(DecksController::class)->list(
                    Request::create('/decks', parameters: ['limit' => $limit]), $user, $em,
                    static::getContainer()->get(CardLocalizationService::class), $query);
                self::assertSame(200, $response->getStatusCode());
                self::assertLessThanOrEqual(21, $metrics->metrics()['query_count']);
                self::assertSame(0, $em->getUnitOfWork()->size());
            }
            $db = $em->getConnection();
            $db->executeStatement("INSERT INTO deck_analysis_snapshot
                (id, deck_id, deck_hash, options_hash, analyzer_version, semantic_data_version, mana_data_version, combo_data_version, rules_version, result_json, calculated_at, created_at, updated_at)
                SELECT id, id, 'test', 'test', 'test', 'test', 'test', 'test', 'test', '{\"bracket\": {\"bracket\": 3}}'::jsonb,
                    updated_at, updated_at, updated_at FROM deck");
            $metrics->reset();
            $page = $query->page(OwnedDeckListFixture::OWNER, limit: 100);
            self::assertSame(3, $metrics->metrics()['query_count']);
            self::assertLessThanOrEqual(301, $metrics->metrics()['rows'], 'Bracket lookup must return page IDs only.');
            foreach ($page['data'] as $deck) self::assertSame(['bracket' => 3, 'label' => 'Upgraded'], $deck['bracket']);
            $db->executeStatement("UPDATE deck_analysis_snapshot SET updated_at = updated_at - interval '1 second'");
            self::assertNull($query->page(OwnedDeckListFixture::OWNER, limit: 1)['data'][0]['bracket']);
        } finally {
            OwnedDeckListFixture::drop($em);
        }
    }
}
