<?php

declare(strict_types=1);

namespace DoctrineMigrations;

use Doctrine\DBAL\Schema\Schema;
use Doctrine\Migrations\AbstractMigration;

final class Version20261221170000 extends AbstractMigration
{
    public function getDescription(): string
    {
        return 'Persist Table Assistant realtime notifications in transaction order.';
    }

    public function up(Schema $schema): void
    {
        $this->addSql(<<<'SQL'
CREATE TABLE table_assistant_realtime_outbox (
    sequence BIGSERIAL PRIMARY KEY,
    room_id VARCHAR(36) NOT NULL REFERENCES room(id) ON DELETE CASCADE,
    event JSONB NOT NULL,
    available_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    attempts INTEGER NOT NULL DEFAULT 0
)
SQL);
        $this->addSql('CREATE INDEX idx_table_assistant_realtime_room_sequence ON table_assistant_realtime_outbox(room_id, sequence)');
        $this->addSql('CREATE INDEX idx_table_assistant_realtime_available ON table_assistant_realtime_outbox(available_at, sequence)');
    }

    public function down(Schema $schema): void
    {
        $this->addSql('DROP TABLE table_assistant_realtime_outbox');
    }
}
