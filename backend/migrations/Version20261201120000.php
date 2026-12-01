<?php

declare(strict_types=1);

namespace DoctrineMigrations;

use Doctrine\DBAL\Schema\Schema;
use Doctrine\Migrations\AbstractMigration;

final class Version20261201120000 extends AbstractMigration
{
    public function getDescription(): string
    {
        return 'Index active games missing a lifecycle deadline for bounded presence reconciliation.';
    }

    public function up(Schema $schema): void
    {
        $this->addSql("CREATE INDEX idx_game_missing_lifecycle ON game (id) WHERE status = 'active' AND next_lifecycle_at IS NULL AND runtime_closing = FALSE");
    }

    public function down(Schema $schema): void
    {
        $this->addSql('DROP INDEX idx_game_missing_lifecycle');
    }
}
