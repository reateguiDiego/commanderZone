<?php

namespace App\Infrastructure\Scryfall;

use App\Application\Card\CardsLanguageService;
use Symfony\Component\Console\Attribute\AsCommand;
use Symfony\Component\Console\Command\Command;
use Symfony\Component\Console\Input\InputInterface;
use Symfony\Component\Console\Output\OutputInterface;

#[AsCommand(name: 'app:card-language-coverage:warm', description: 'Precomputes card language coverage outside HTTP requests.')]
final class CardLanguageCoverageWarmCommand extends Command
{
    public function __construct(private readonly CardsLanguageService $languages)
    {
        parent::__construct();
    }

    protected function execute(InputInterface $input, OutputInterface $output): int
    {
        $coverage = $this->languages->warmCoverage();
        $output->writeln(sprintf('Card language coverage prepared for %d languages.', count($coverage)));

        return Command::SUCCESS;
    }
}
