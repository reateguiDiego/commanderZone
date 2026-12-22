<?php

namespace App\Application\Community;

use App\Infrastructure\Observability\RequestPerformanceContext;
use Doctrine\DBAL\ArrayParameterType;
use Doctrine\DBAL\Connection;
use Symfony\Component\DependencyInjection\Attribute\Autowire;
use Symfony\Contracts\Cache\ItemInterface;
use Symfony\Contracts\Cache\TagAwareCacheInterface;

final class CommunityCache
{
    public function __construct(
        #[Autowire(service: 'cache.community')] private readonly TagAwareCacheInterface $cache,
        private readonly RequestPerformanceContext $performance,
        private readonly ?Connection $connection = null,
    ) {
    }

    public function remember(string $key, int $ttl, callable $resolver, array $tags = []): mixed
    {
        $family = explode('.', $key)[1] ?? 'unknown';
        if (str_starts_with($family, 'uncached-')) return $resolver();
        $tags = $tags !== [] ? $tags : ['community.'.$family];
        $revisionTags = array_values(array_filter($tags, static fn (string $tag): bool => in_array($tag, ['community.home', 'community.decks'], true) || str_starts_with($tag, 'community.user.')));
        if ($this->connection !== null) {
            $revisionTags[] = 'community.catalog';
            if ($family === 'user') $revisionTags[] = 'community.profiles';
            $revisions = $this->connection->fetchAllKeyValue(
                'SELECT tag, revision FROM community_analysis_cache_revision WHERE tag IN (?) ORDER BY tag',
                [$revisionTags],
                [ArrayParameterType::STRING],
            );
            $revisions['catalog.locale'] = $this->connection->fetchOne('SELECT revision FROM card_locale_revision WHERE id = 1');
            $key .= '.'.hash('sha256', json_encode($revisions, JSON_THROW_ON_ERROR));
        }
        $computed = false;
        $value = $this->performance->measure('community.'.$family.'.lookup', function () use ($key, $ttl, $resolver, $tags, $family, &$computed): mixed {
            return $this->cache->get($key, function (ItemInterface $item) use ($ttl, $resolver, $tags, $family, &$computed): mixed {
                $computed = true;
                $item->expiresAfter($ttl);
                $item->tag($tags);
                return $this->performance->measure('community.'.$family.'.compute', $resolver);
            });
        });
        return $this->performance->measure('community.'.$family.'.'.($computed ? 'miss' : 'hit'), fn () => $value);
    }

    public function invalidate(array $tags): void
    {
        if ($tags !== []) $this->cache->invalidateTags(array_values(array_unique($tags)));
    }
}
