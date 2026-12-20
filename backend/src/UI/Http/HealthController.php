<?php

namespace App\UI\Http;

use Symfony\Component\HttpFoundation\JsonResponse;
use Symfony\Component\Routing\Attribute\Route;

final class HealthController
{
    public function __construct(private readonly string $capacityStatusPath = '/var/lib/commanderzone-capacity-public/status.json')
    {
    }

    #[Route('/healthz', methods: ['GET'])]
    public function healthz(): JsonResponse
    {
        return new JsonResponse(['status' => 'ok']);
    }

    #[Route('/readyz', methods: ['GET'])]
    public function readyz(): JsonResponse
    {
        return new JsonResponse(['status' => 'ready']);
    }

    #[Route('/capacity/{level}', requirements: ['level' => 'preventive|warning|critical'], methods: ['GET'])]
    public function capacity(string $level): JsonResponse
    {
        $threshold = ['preventive' => 1, 'warning' => 2, 'critical' => 3][$level];
        $raw = @file_get_contents($this->capacityStatusPath);
        $sample = is_string($raw) ? json_decode($raw, true) : null;
        $healthy = is_array($sample)
            && is_numeric($sample['timestamp'] ?? null)
            && abs(time() - (float) $sample['timestamp']) <= 150
            && is_int($sample['level'] ?? null)
            && $sample['level'] >= 0
            && $sample['level'] < $threshold;

        return new JsonResponse(['status' => $healthy ? 'ok' : 'unavailable'], $healthy ? 200 : 503, [
            'Cache-Control' => 'no-store',
        ]);
    }
}
