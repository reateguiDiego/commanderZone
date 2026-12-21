<?php

declare(strict_types=1);

namespace DoctrineMigrations;

use Doctrine\DBAL\Schema\Schema;
use Doctrine\Migrations\AbstractMigration;

final class Version20261219160000 extends AbstractMigration
{
    public function getDescription(): string
    {
        return 'Support folded prefix searches with B-tree pattern indexes.';
    }

    public function isTransactional(): bool
    {
        return false;
    }

    public function up(Schema $schema): void
    {
        foreach ($this->expressions() as $name => [$table, $expression]) {
            $this->addSql(sprintf('CREATE INDEX CONCURRENTLY %s ON %s ((LOWER(immutable_unaccent(%s))) text_pattern_ops)', $name, $table, $expression));
        }
    }

    public function down(Schema $schema): void
    {
        foreach (array_keys($this->expressions()) as $name) {
            $this->addSql('DROP INDEX CONCURRENTLY '.$name);
        }
    }

    private function expressions(): array
    {
        return [
            'idx_card_name_folded_prefix' => ['card', 'normalized_name'],
            'idx_card_printed_folded_prefix' => ['card', "COALESCE(printed_name, '')"],
            'idx_card_flavor_folded_prefix' => ['card', "COALESCE(flavor_name, '')"],
            'idx_locale_name_folded_prefix' => ['card_print_locale', "COALESCE(name, '')"],
            'idx_locale_printed_folded_prefix' => ['card_print_locale', "COALESCE(printed_name, '')"],
        ];
    }
}
