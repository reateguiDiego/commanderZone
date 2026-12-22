<?php

declare(strict_types=1);

namespace DoctrineMigrations;

use Doctrine\DBAL\Schema\Schema;
use Doctrine\Migrations\AbstractMigration;

final class Version20261221130000 extends AbstractMigration
{
    public function getDescription(): string
    {
        return 'Invalidate shared Community reads on public deck and profile changes.';
    }

    public function up(Schema $schema): void
    {
        $this->addSql(<<<'SQL'
CREATE FUNCTION community_bump_tags(tags text[]) RETURNS void LANGUAGE sql AS $$
    INSERT INTO public.community_analysis_cache_revision(tag, revision)
    SELECT DISTINCT tag, 1 FROM unnest(tags) AS tag ORDER BY tag
    ON CONFLICT (tag) DO UPDATE SET revision = community_analysis_cache_revision.revision + 1
$$
SQL);
        $this->addSql(<<<'SQL'
CREATE OR REPLACE FUNCTION bump_community_analysis_cache_revision() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    owner_id VARCHAR(36);
BEGIN
    SELECT d.owner_id INTO owner_id FROM public.deck d WHERE d.id = NEW.deck_id;
    IF owner_id IS NOT NULL THEN
        PERFORM community_bump_tags(ARRAY['community.home', 'community.decks', 'community.user.' || owner_id]);
    END IF;
    RETURN NEW;
END;
$$
SQL);
        $this->addSql(<<<'SQL'
CREATE FUNCTION community_deck_changed() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    tags text[] := ARRAY['community.home', 'community.decks'];
    relevant boolean := false;
BEGIN
    IF TG_OP <> 'INSERT' THEN
        IF OLD.visibility = 'public' AND OLD.is_valid THEN
            relevant := true;
            tags := array_append(tags, 'community.user.' || OLD.owner_id);
            tags := array_append(tags, 'community.detail.' || OLD.id);
        END IF;
    END IF;
    IF TG_OP <> 'DELETE' THEN
        IF NEW.visibility = 'public' AND NEW.is_valid THEN
            relevant := true;
            tags := array_append(tags, 'community.user.' || NEW.owner_id);
            tags := array_append(tags, 'community.detail.' || NEW.id);
        END IF;
    END IF;
    IF relevant THEN
        PERFORM community_bump_tags(tags);
    END IF;
    RETURN NULL;
END;
$$
SQL);
        $this->addSql('CREATE TRIGGER community_deck_changed AFTER INSERT OR UPDATE OR DELETE ON deck FOR EACH ROW EXECUTE FUNCTION community_deck_changed()');
        $this->addSql(<<<'SQL'
CREATE FUNCTION community_deck_card_changed() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    tags text[];
BEGIN
    SELECT array_agg(DISTINCT tag) INTO tags
    FROM public.deck d
    CROSS JOIN LATERAL unnest(ARRAY['community.home', 'community.decks', 'community.user.' || d.owner_id, 'community.detail.' || d.id]) tag
    WHERE d.visibility = 'public' AND d.is_valid
      AND d.id IN (CASE WHEN TG_OP <> 'INSERT' THEN OLD.deck_id END, CASE WHEN TG_OP <> 'DELETE' THEN NEW.deck_id END);
    IF tags IS NOT NULL THEN
        PERFORM community_bump_tags(tags);
    END IF;
    RETURN NULL;
END;
$$
SQL);
        $this->addSql('CREATE TRIGGER community_deck_card_changed AFTER INSERT OR UPDATE OR DELETE ON deck_card FOR EACH ROW EXECUTE FUNCTION community_deck_card_changed()');
        $this->addSql(<<<'SQL'
CREATE FUNCTION community_profile_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF ROW(OLD.display_name, OLD.public_handle, OLD.avatar_type, OLD.avatar_preset, OLD.avatar_initial_letter, OLD.avatar_initial_background_color, OLD.avatar_initial_text_color, OLD.avatar_image_data, OLD.display_name_style_preset, OLD.display_name_style_text_color)
            IS NOT DISTINCT FROM
           ROW(NEW.display_name, NEW.public_handle, NEW.avatar_type, NEW.avatar_preset, NEW.avatar_initial_letter, NEW.avatar_initial_background_color, NEW.avatar_initial_text_color, NEW.avatar_image_data, NEW.display_name_style_preset, NEW.display_name_style_text_color) THEN
            RETURN NULL;
        END IF;
    END IF;
    PERFORM community_bump_tags(ARRAY['community.profiles', 'community.user.' || COALESCE(NEW.id, OLD.id)]);
    RETURN NULL;
END;
$$
SQL);
        $this->addSql('CREATE TRIGGER community_profile_changed AFTER INSERT OR UPDATE OF display_name, public_handle, avatar_type, avatar_preset, avatar_initial_letter, avatar_initial_background_color, avatar_initial_text_color, avatar_image_data, display_name_style_preset, display_name_style_text_color OR DELETE ON app_user FOR EACH ROW EXECUTE FUNCTION community_profile_changed()');
        $this->addSql(<<<'SQL'
CREATE FUNCTION community_catalog_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM community_bump_tags(ARRAY['community.catalog']);
    RETURN NULL;
END;
$$
SQL);
        foreach (['card', 'card_print'] as $table) {
            $this->addSql('CREATE TRIGGER community_catalog_changed AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE ON '.$table.' FOR EACH STATEMENT EXECUTE FUNCTION community_catalog_changed()');
        }
    }

    public function down(Schema $schema): void
    {
        foreach (['card', 'card_print'] as $table) {
            $this->addSql('DROP TRIGGER IF EXISTS community_catalog_changed ON '.$table);
        }
        $this->addSql('DROP FUNCTION IF EXISTS community_catalog_changed()');
        $this->addSql('DROP TRIGGER community_profile_changed ON app_user');
        $this->addSql('DROP FUNCTION community_profile_changed()');
        $this->addSql('DROP TRIGGER community_deck_card_changed ON deck_card');
        $this->addSql('DROP FUNCTION community_deck_card_changed()');
        $this->addSql('DROP TRIGGER community_deck_changed ON deck');
        $this->addSql('DROP FUNCTION community_deck_changed()');
        $this->addSql(<<<'SQL'
CREATE OR REPLACE FUNCTION bump_community_analysis_cache_revision() RETURNS trigger LANGUAGE plpgsql AS $$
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
        $this->addSql('DROP FUNCTION community_bump_tags(text[])');
    }
}
