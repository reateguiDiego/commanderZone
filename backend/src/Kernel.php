<?php

namespace App;

use Symfony\Bundle\FrameworkBundle\Kernel\MicroKernelTrait;
use Symfony\Component\HttpKernel\Kernel as BaseKernel;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Symfony\Component\HttpKernel\HttpKernelInterface;

class Kernel extends BaseKernel
{
    use MicroKernelTrait;

    public function handle(Request $request, int $type = HttpKernelInterface::MAIN_REQUEST, bool $catch = true): Response
    {
        if ($type === HttpKernelInterface::MAIN_REQUEST && $request->server->get('FRANKENPHP_WORKER')) {
            // The runtime merges initial server variables into every worker request.
            $request->server->set('CZ_PHP_ENTRY_NS', hrtime(true));
        }

        return parent::handle($request, $type, $catch);
    }
}
