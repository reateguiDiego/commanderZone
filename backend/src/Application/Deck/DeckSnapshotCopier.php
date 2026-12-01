<?php

namespace App\Application\Deck;

use Doctrine\DBAL\Connection;
use Symfony\Component\Uid\Uuid;

final class DeckSnapshotCopier
{
    private const SNAPSHOT_COLUMNS = [
        'deck_analysis_snapshot' => [
            'id', 'deck_id', 'deck_hash', 'options_hash', 'analyzer_version', 'semantic_data_version',
            'mana_data_version', 'combo_data_version', 'rules_version', 'result_json', 'calculated_at',
            'created_at', 'updated_at',
        ],
        'deck_advanced_analysis_snapshot' => [
            'id', 'deck_id', 'deck_hash', 'analyzer_version', 'semantic_data_version', 'mana_data_version',
            'combo_data_version', 'rules_version', 'monte_carlo_version', 'monte_carlo_runs', 'monte_carlo_seed',
            'result_json', 'calculated_at', 'created_at', 'updated_at',
        ],
        'deck_editor_token_snapshot' => [
            'id', 'deck_id', 'deck_hash', 'card_language', 'payload_version', 'token_data_version',
            'result_json', 'calculated_at', 'created_at', 'updated_at',
        ],
    ];

    public function __construct(private readonly Connection $connection)
    {
    }

    public function copy(string $sourceDeckId, string $copyDeckId): void
    {
        foreach (array_keys(self::SNAPSHOT_COLUMNS) as $table) {
            $this->copyTable($table, $sourceDeckId, $copyDeckId);
        }
    }

    private function copyTable(string $table, string $sourceDeckId, string $copyDeckId): void
    {
        $quotedTable = $this->connection->quoteIdentifier($table);
        $snapshotIds = $this->connection->fetchFirstColumn(
            sprintf('SELECT id FROM %s WHERE deck_id = :deck_id', $quotedTable),
            ['deck_id' => $sourceDeckId],
        );
        $columns = self::SNAPSHOT_COLUMNS[$table];
        $columnSql = implode(', ', array_map(
            fn (string $column): string => $this->connection->quoteIdentifier($column),
            $columns,
        ));
        $selectSql = implode(', ', array_map(
            fn (string $column): string => match ($column) {
                'id' => ':new_id',
                'deck_id' => ':copy_deck_id',
                default => $this->connection->quoteIdentifier($column),
            },
            $columns,
        ));

        foreach ($snapshotIds as $snapshotId) {
            $this->connection->executeStatement(
                sprintf(
                    'INSERT INTO %s (%s) SELECT %s FROM %s WHERE id = :source_snapshot_id',
                    $quotedTable,
                    $columnSql,
                    $selectSql,
                    $quotedTable,
                ),
                [
                    'new_id' => Uuid::v7()->toRfc4122(),
                    'copy_deck_id' => $copyDeckId,
                    'source_snapshot_id' => $snapshotId,
                ],
            );
        }
    }
}
