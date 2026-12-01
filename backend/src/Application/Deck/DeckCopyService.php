<?php

namespace App\Application\Deck;

use App\Domain\Deck\Deck;
use App\Domain\Deck\DeckCard;
use App\Domain\Deck\DeckFolder;
use App\Domain\User\User;

final class DeckCopyService
{
    public function createCommunityCopy(Deck $source, User $owner): Deck
    {
        $copy = new Deck($owner, $source->name(), $source->creatorUser());
        $copy->setFormat($source->format());
        $this->copyCards($source, $copy);
        $copy->setVisibility(Deck::VISIBILITY_PRIVATE);
        $copy->markValidationResult(true);

        return $copy;
    }

    public function createOwnedDuplicate(
        Deck $source,
        string $name,
        ?DeckFolder $folder,
        string $visibility,
        string $backgroundName,
        string $sleevesName,
    ): Deck {
        $copy = new Deck($source->owner(), $name, $source->creatorUser());
        $copy->setFormat($source->format());
        $this->copyCards($source, $copy);
        $copy->setVisibility($visibility);
        $copy->moveToFolder($folder);
        $copy->setBackgroundName($backgroundName);
        $copy->setSleevesName($sleevesName);
        $copy->markValidationResult($source->isValid());

        return $copy;
    }

    private function copyCards(Deck $source, Deck $copy): void
    {
        foreach ($source->cards() as $sourceCard) {
            if (!$sourceCard instanceof DeckCard) {
                continue;
            }

            $copy->addOrIncrementCard($sourceCard->card(), $sourceCard->quantity(), $sourceCard->section());
        }
    }
}
