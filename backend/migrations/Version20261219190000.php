<?php

declare(strict_types=1);

namespace DoctrineMigrations;

use Doctrine\DBAL\Schema\Schema;
use Doctrine\Migrations\AbstractMigration;

final class Version20261219190000 extends AbstractMigration
{
    public function getDescription(): string
    {
        return 'Invalidate cached card search options on catalog changes.';
    }

    public function up(Schema $schema): void
    {
        $this->addSql('CREATE TABLE card_search_options_revision (id SMALLINT PRIMARY KEY CHECK (id = 1), revision BIGINT NOT NULL)');
        $this->addSql('INSERT INTO card_search_options_revision VALUES (1, FLOOR(EXTRACT(EPOCH FROM clock_timestamp()) * 1000000)::BIGINT)');
        $this->addSql(<<<'SQL'
CREATE FUNCTION bump_card_search_options_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE public.card_search_options_revision SET revision = revision + 1 WHERE id = 1;
    RETURN NULL;
END;
$$
SQL);
        foreach (['card_search_option', 'card_search_set_option'] as $table) {
            $this->addSql('CREATE TRIGGER card_search_options_revision_changed AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE ON '.$table.' FOR EACH STATEMENT EXECUTE FUNCTION bump_card_search_options_revision()');
        }
    }

    public function down(Schema $schema): void
    {
        foreach (['card_search_option', 'card_search_set_option'] as $table) {
            $this->addSql('DROP TRIGGER card_search_options_revision_changed ON '.$table);
        }
        $this->addSql('DROP FUNCTION bump_card_search_options_revision()');
        $this->addSql('DROP TABLE card_search_options_revision');
    }
}
