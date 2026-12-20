<?php

namespace App\Application\Game\WebSocket;

use Doctrine\DBAL\Connection;
use App\Domain\Room\Room;

final readonly class GameWebsocketAccessQuery
{
    public function __construct(private Connection $connection)
    {
    }

    /** @return array{allowed:bool,canControl:bool,snapshot:array<string,mixed>}|null */
    public function forUser(string $gameId, string $userId): ?array
    {
        $row = $this->connection->fetchAssociative(<<<'SQL'
SELECT r.status AS room_status, r.owner_id,
       EXISTS (SELECT 1 FROM room_player p WHERE p.room_id = r.id AND p.user_id = :user) AS member,
       json_build_object(
           'visibility', json_build_object('viewerBits', g.snapshot->'visibility'->'viewerBits'),
           'players', (SELECT json_object_agg(player_id, true)
               FROM json_object_keys(CASE WHEN json_typeof(g.snapshot->'players') = 'object'
                   THEN g.snapshot->'players' ELSE '{}'::json END) AS player_id)
       ) AS access_snapshot
FROM game g JOIN room r ON r.id = g.room_id
WHERE g.id = :game
SQL, ['game' => $gameId, 'user' => $userId]);
        if ($row === false) {
            return null;
        }

        $member = filter_var($row['member'], FILTER_VALIDATE_BOOL);
        $allowed = $row['room_status'] !== Room::STATUS_ARCHIVED && ($member || $row['owner_id'] === $userId);

        return [
            'allowed' => $allowed,
            'canControl' => $allowed && $member,
            'snapshot' => json_decode((string) $row['access_snapshot'], true, 512, JSON_THROW_ON_ERROR),
        ];
    }
}
