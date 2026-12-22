<?php

declare(strict_types=1);

namespace App\Infrastructure\Security;

use App\Application\Auth\ImpersonationContext;
use Symfony\Component\EventDispatcher\EventSubscriberInterface;
use Symfony\Component\HttpFoundation\JsonResponse;
use Symfony\Component\HttpKernel\Event\ControllerEvent;
use Symfony\Component\HttpKernel\KernelEvents;

final readonly class AdminImpersonationSubscriber implements EventSubscriberInterface
{
    public function __construct(private ImpersonationContext $impersonation)
    {
    }

    public static function getSubscribedEvents(): array
    {
        return [KernelEvents::CONTROLLER => 'restrictAdministration'];
    }

    public function restrictAdministration(ControllerEvent $event): void
    {
        if (!$event->isMainRequest() || !str_starts_with($event->getRequest()->getPathInfo(), '/admin/')) {
            return;
        }

        if ($this->impersonation->isImpersonated()) {
            $event->setController(static fn (): JsonResponse => new JsonResponse([
                'error' => 'Impersonated sessions cannot access administration.',
            ], 403));
        }
    }
}
