<?php

declare(strict_types=1);

namespace DoctrineMigrations;

use Doctrine\DBAL\Schema\Schema;
use Doctrine\Migrations\AbstractMigration;

final class Version20261222020000 extends AbstractMigration
{
    public function getDescription(): string
    {
        return 'Persist idempotent game chat command receipts independently of gameplay versions.';
    }

    public function up(Schema $schema): void
    {
        $this->addSql('CREATE TABLE game_chat_command_receipt (game_id VARCHAR(36) NOT NULL REFERENCES game(id) ON DELETE CASCADE, actor_id VARCHAR(36) NOT NULL REFERENCES app_user(id) ON DELETE CASCADE, action_id VARCHAR(120) NOT NULL, fingerprint VARCHAR(64) NOT NULL, event JSONB NOT NULL, PRIMARY KEY(game_id, actor_id, action_id))');
    }

    public function down(Schema $schema): void
    {
        $this->addSql('DROP TABLE game_chat_command_receipt');
    }
}
