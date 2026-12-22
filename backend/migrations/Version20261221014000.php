<?php

declare(strict_types=1);

namespace DoctrineMigrations;

use Doctrine\DBAL\Schema\Schema;
use Doctrine\Migrations\AbstractMigration;

final class Version20261221014000 extends AbstractMigration
{
    public function getDescription(): string
    {
        return 'Share community cache invalidation for analysis snapshots across backend implementations.';
    }

    public function up(Schema $schema): void
    {
        $this->addSql('CREATE TABLE community_analysis_cache_revision (tag VARCHAR(100) PRIMARY KEY, revision BIGINT NOT NULL)');
        $this->addSql(<<<'SQL'
CREATE FUNCTION bump_community_analysis_cache_revision() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    owner_id VARCHAR(36);
BEGIN
    SELECT d.owner_id INTO owner_id FROM public.deck d WHERE d.id = NEW.deck_id;
    IF owner_id IS NOT NULL THEN
        INSERT INTO public.community_analysis_cache_revision(tag, revision)
        VALUES ('community.home', 1), ('community.decks', 1), ('community.user.' || owner_id, 1)
        ON CONFLICT (tag) DO UPDATE SET revision = community_analysis_cache_revision.revision + 1;
    END IF;
    RETURN NEW;
END;
$$
SQL);
        $this->addSql('CREATE TRIGGER community_analysis_snapshot_changed AFTER INSERT OR UPDATE ON deck_analysis_snapshot FOR EACH ROW EXECUTE FUNCTION bump_community_analysis_cache_revision()');
    }

    public function down(Schema $schema): void
    {
        $this->addSql('DROP TRIGGER community_analysis_snapshot_changed ON deck_analysis_snapshot');
        $this->addSql('DROP FUNCTION bump_community_analysis_cache_revision()');
        $this->addSql('DROP TABLE community_analysis_cache_revision');
    }
}
