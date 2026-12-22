<?php

namespace App\Tests\Application;

use App\Application\Community\CommunityCache;
use App\Infrastructure\Observability\RequestPerformanceContext;
use PHPUnit\Framework\TestCase;
use Symfony\Component\Cache\Adapter\ArrayAdapter;
use Symfony\Component\Cache\Adapter\TagAwareAdapter;

final class CommunityCacheTest extends TestCase
{
    public function testLookupIncludesTimeSpentWaitingForACachedValue(): void
    {
        $performance = new RequestPerformanceContext();
        $adapter = $this->createMock(\Symfony\Contracts\Cache\TagAwareCacheInterface::class);
        $adapter->expects(self::once())->method('get')->willReturnCallback(function (): string {
            // Simulate an adapter waiting for another process to populate the key.
            usleep(30_000);
            return 'shared';
        });
        $cache = new CommunityCache($adapter, $performance);
        self::assertSame('shared', $cache->remember('community.home.waiting', 60, function (): never {
            self::fail('A cache hit must not recompute the value.');
        }));
        $stages = $performance->metrics()['stages'];
        self::assertGreaterThanOrEqual(20, $stages['community.home.lookup']['duration_ms']);
        self::assertSame(1, $stages['community.home.hit']['calls']);
        self::assertArrayNotHasKey('community.home.compute', $stages);
    }

    public function testLookupRecordsFailedCalculations(): void
    {
        $performance = new RequestPerformanceContext();
        $cache = new CommunityCache(new TagAwareAdapter(new ArrayAdapter()), $performance);
        try {
            $cache->remember('community.home.error', 60, function () use ($performance): never {
                $performance->recordQuery(1, 0, true);
                throw new \RuntimeException('failed');
            });
            self::fail('The calculation error must propagate.');
        } catch (\RuntimeException $error) {
            self::assertSame('failed', $error->getMessage());
        }
        $stages = $performance->metrics()['stages'];
        self::assertSame(1, $stages['community.home.lookup']['queries']);
        self::assertSame(1, $stages['community.home.compute']['queries']);
        self::assertArrayNotHasKey('community.home.hit', $stages);
    }

    public function testIndependentProcessesShareOneColdCalculation(): void
    {
        $directory = dirname(__DIR__, 2).'/var/community-cache-test-'.bin2hex(random_bytes(8));
        mkdir($directory, 0700, true);
        touch($directory.'/lock');
        $children = [];
        try {
            for ($i = 0; $i < 4; ++$i) {
                $pipes = [];
                $process = proc_open([PHP_BINARY, __DIR__.'/../Support/community-cache-worker.php', $directory], [0 => ['pipe', 'r'], 1 => ['pipe', 'w'], 2 => ['pipe', 'w']], $pipes);
                self::assertIsResource($process);
                fclose($pipes[0]);
                $children[] = [$process, $pipes];
            }
            foreach ($children as [$process, $pipes]) {
                $output = stream_get_contents($pipes[1]);
                $error = stream_get_contents($pipes[2]);
                fclose($pipes[1]); fclose($pipes[2]);
                self::assertSame(0, proc_close($process), $error);
                self::assertSame('shared', $output);
            }
            self::assertSame("computed\n", file_get_contents($directory.'/computations.txt'));
        } finally {
            (new \Symfony\Component\Filesystem\Filesystem())->remove($directory);
        }
    }

    public function testHitsExpiryAndOwnerScopedInvalidation(): void
    {
        $cache = new CommunityCache(new TagAwareAdapter(new ArrayAdapter()), new RequestPerformanceContext());
        $calls = 0;
        $compute = function () use (&$calls): array { return ['revision' => ++$calls]; };
        self::assertSame(['revision' => 1], $cache->remember('community.user.a', 60, $compute, ['community.user.a']));
        self::assertSame(['revision' => 2], $cache->remember('community.user.b', 60, $compute, ['community.user.b']));
        $cache->invalidate(['community.user.a']);
        self::assertSame(['revision' => 3], $cache->remember('community.user.a', 60, $compute, ['community.user.a']));
        self::assertSame(['revision' => 2], $cache->remember('community.user.b', 60, $compute, ['community.user.b']));
        $cache->remember('community.home.expired', -1, $compute);
        self::assertSame(['revision' => 5], $cache->remember('community.home.expired', 60, $compute));
    }

    public function testSharedSnapshotRevisionInvalidatesOnlyAffectedTags(): void
    {
        $connection = $this->createMock(\Doctrine\DBAL\Connection::class);
        $revisions = ['community.home' => 1, 'community.decks' => 1, 'community.user.a' => 1, 'community.user.b' => 1];
        $connection->method('fetchAllKeyValue')->willReturnCallback(static function (string $sql, array $params) use (&$revisions): array {
            return array_intersect_key($revisions, array_flip($params[0]));
        });
        $cache = new CommunityCache(new TagAwareAdapter(new ArrayAdapter()), new RequestPerformanceContext(), $connection);
        $calls = 0;
        $compute = static function () use (&$calls): int { return ++$calls; };
        self::assertSame(1, $cache->remember('community.home.key', 60, $compute));
        self::assertSame(2, $cache->remember('community.decks.key', 60, $compute));
        self::assertSame(3, $cache->remember('community.user.a', 60, $compute, ['community.user.a']));
        self::assertSame(4, $cache->remember('community.user.b', 60, $compute, ['community.user.b']));
        self::assertSame(1, $cache->remember('community.home.key', 60, $compute));
        ++$revisions['community.home'];
        ++$revisions['community.decks'];
        ++$revisions['community.user.a'];
        self::assertSame(5, $cache->remember('community.home.key', 60, $compute));
        self::assertSame(6, $cache->remember('community.decks.key', 60, $compute));
        self::assertSame(7, $cache->remember('community.user.a', 60, $compute, ['community.user.a']));
        self::assertSame(4, $cache->remember('community.user.b', 60, $compute, ['community.user.b']));
    }

    public function testUncacheableQueriesAndFailuresAreNotStored(): void
    {
        $cache = new CommunityCache(new TagAwareAdapter(new ArrayAdapter()), new RequestPerformanceContext());
        $calls = 0;
        $compute = function () use (&$calls): int { return ++$calls; };
        self::assertSame(1, $cache->remember('community.uncached-decks.query', 60, $compute));
        self::assertSame(2, $cache->remember('community.uncached-decks.query', 60, $compute));
        try { $cache->remember('community.home.failed', 60, fn () => throw new \RuntimeException('failed')); }
        catch (\RuntimeException $error) { self::assertSame('failed', $error->getMessage()); }
        self::assertSame(3, $cache->remember('community.home.failed', 60, $compute));
    }
}
