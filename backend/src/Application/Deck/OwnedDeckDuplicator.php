<?php

namespace App\Application\Deck;

use App\Application\Community\CommunityCache;
use App\Domain\Deck\Deck;
use App\Domain\Deck\DeckFolder;
use Doctrine\DBAL\Connection;
use Doctrine\ORM\EntityManagerInterface;

final class OwnedDeckDuplicator
{
    public function __construct(
        private readonly EntityManagerInterface $entityManager,
        private readonly Connection $connection,
        private readonly DeckCopyService $deckCopyService,
        private readonly DeckSnapshotCopier $snapshotCopier,
        private readonly ?CommunityCache $communityCache = null,
    ) {
    }

    public function duplicate(
        Deck $source,
        string $name,
        ?DeckFolder $folder,
        string $visibility,
        string $backgroundName,
        string $sleevesName,
    ): Deck
    {
        $this->connection->beginTransaction();

        try {
            $this->assertNameIsAvailable($source, $name);
            $copy = $this->deckCopyService->createOwnedDuplicate(
                $source,
                $name,
                $folder,
                $visibility,
                $backgroundName,
                $sleevesName,
            );
            $this->ensureUniqueSlug($copy);
            $this->entityManager->persist($copy);
            $this->entityManager->flush();
            $this->snapshotCopier->copy($source->id(), $copy->id());
            $this->connection->commit();
        } catch (\Throwable $error) {
            $this->connection->rollBack();

            throw $error;
        }

        if ($copy->visibility() === Deck::VISIBILITY_PUBLIC) {
            $this->communityCache?->invalidate([
                'community.home',
                'community.decks',
                'community.user.'.$copy->owner()->id(),
            ]);
        }

        return $copy;
    }

    private function assertNameIsAvailable(Deck $source, string $name): void
    {
        $exists = $this->connection->fetchOne(
            'SELECT 1 FROM deck WHERE owner_id = :owner_id AND LOWER(name) = LOWER(:name)',
            [
                'owner_id' => $source->owner()->id(),
                'name' => $name,
            ],
        );

        if ($exists !== false) {
            throw new DeckNameAlreadyExists('A deck with this name already exists.');
        }
    }

    private function ensureUniqueSlug(Deck $deck): void
    {
        for ($attempt = 0; $attempt < 5; ++$attempt) {
            if ($attempt === 0) {
                $deck->ensureSlug();
            } else {
                $deck->regenerateSlug();
            }

            $slug = $deck->slug();
            if ($slug === null || $slug === '') {
                continue;
            }

            if ($this->connection->fetchOne('SELECT 1 FROM deck WHERE slug = :slug', ['slug' => $slug]) === false) {
                return;
            }
        }

        throw new \RuntimeException('Could not generate a unique deck slug.');
    }
}
