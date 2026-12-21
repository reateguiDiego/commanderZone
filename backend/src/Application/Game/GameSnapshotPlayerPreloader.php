<?php

namespace App\Application\Game;

use App\Domain\Room\Room;
use App\Domain\Room\RoomPlayer;
use Doctrine\ORM\EntityManagerInterface;

final readonly class GameSnapshotPlayerPreloader
{
    public function __construct(private EntityManagerInterface $entityManager)
    {
    }

    public function preload(Room $room): void
    {
        $this->entityManager->createQueryBuilder()
            ->select('player', 'playerUser', 'deck', 'role')
            ->from(RoomPlayer::class, 'player')
            ->innerJoin('player.user', 'playerUser')
            ->leftJoin('playerUser.roles', 'role')
            ->leftJoin('player.deck', 'deck')
            ->where('player.room = :room')
            ->setParameter('room', $room)
            ->getQuery()
            ->getResult();
    }
}
