<?php

declare(strict_types=1);

namespace DoctrineMigrations;

use Doctrine\DBAL\Schema\Schema;
use Doctrine\Migrations\AbstractMigration;

final class Version20261222010000 extends AbstractMigration
{
    public function getDescription(): string
    {
        return 'Persist lifecycle Mercure notifications until delivery succeeds.';
    }

    public function up(Schema $schema): void
    {
        $this->addSql(<<<'SQL'
CREATE TABLE lifecycle_notification_outbox (
    sequence BIGSERIAL PRIMARY KEY,
    topic VARCHAR(255) NOT NULL,
    payload JSONB NOT NULL,
    private BOOLEAN NOT NULL DEFAULT FALSE,
    available_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    attempts INTEGER NOT NULL DEFAULT 0
)
SQL);
        $this->addSql('CREATE INDEX idx_lifecycle_notification_topic_sequence ON lifecycle_notification_outbox(topic, sequence)');
        $this->addSql('CREATE INDEX idx_lifecycle_notification_available ON lifecycle_notification_outbox(available_at, sequence)');
    }

    public function down(Schema $schema): void
    {
        $this->addSql('DROP TABLE lifecycle_notification_outbox');
    }
}
