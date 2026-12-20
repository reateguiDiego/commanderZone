<?php

namespace App\Tests\UI;

use App\UI\Http\HealthController;
use PHPUnit\Framework\TestCase;

final class CapacityHealthTest extends TestCase
{
    public function testCapacityLevelsAndStaleSamples(): void
    {
        $path = tempnam(sys_get_temp_dir(), 'capacity-');
        try {
            $controller = new HealthController($path);
            foreach ([0, 1, 2, 3] as $severity) {
                file_put_contents($path, json_encode(['timestamp' => time(), 'level' => $severity]));
                foreach (['preventive' => 1, 'warning' => 2, 'critical' => 3] as $level => $threshold) {
                    $response = $controller->capacity($level);
                    self::assertSame($severity < $threshold ? 200 : 503, $response->getStatusCode());
                    self::assertStringContainsString('no-store', $response->headers->get('Cache-Control'));
                }
            }
            foreach (['invalid', json_encode(['timestamp' => time() - 151, 'level' => 0]), json_encode(['timestamp' => time(), 'level' => -1])] as $sample) {
                file_put_contents($path, $sample);
                self::assertSame(503, $controller->capacity('critical')->getStatusCode());
            }
            unlink($path);
            self::assertSame(503, $controller->capacity('critical')->getStatusCode());
        } finally {
            if (is_file($path)) {
                unlink($path);
            }
        }
    }
}
