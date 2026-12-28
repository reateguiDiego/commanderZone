# Playtest local

Playtest abre la mesa existente con una sola baraja y un único jugador. Se inicia desde los botones de la baraja y no crea partidas ni salas en el servidor. La mesa usa vista cuadrada y oculta la barra de oponentes y la opción de seguir turno. El zoom utiliza los controles y el estado del battlefield existente.

## Alcance

- [x] Preparación de biblioteca y zona de mando, barajado y mulligan configurable con primera devolución gratuita opcional.
- [x] Tapete, fundas, identidad y aspecto de la baraja mediante la mesa existente.
- [x] Robo, consulta, revelación, reordenación y barajado de biblioteca. Movimiento de una o varias cartas entre mano, campo, cementerio, exilio, mando y biblioteca.
- [x] Menús contextuales, arrastre, posiciones, girar y enderezar, enderezar todo, cartas boca abajo y cambio de cara.
- [x] Vida, contadores de jugador y carta, estadísticas editables, daño de comandante y contador de lanzamientos.
- [x] Creación de fichas y copias, contadores de fichas, flechas, anexos y agrupación de cartas en el campo.
- [x] Turnos y fases, tiradas y moneda, registro de acciones local.
- [x] Marcadores y ayudas de partida, como monarca, iniciativa, día/noche, el anillo, emblemas y mazmorras.
- [x] Salida y reinicio local de la partida.
- [x] Recuperación del estado confirmado mediante la URL, incluido el maná.

Las fichas asociadas se obtienen de los datos disponibles en la baraja y en el editor. Las referencias con ID de Scryfall incluyen su imagen directa. Las referencias sin identificador utilizable ni imagen usan la ficha básica. Se pueden crear fichas manualmente por nombre. Emblemas y mazmorras sin datos locales también se crean manualmente. No se consulta el catálogo del backend al jugar.

## Imágenes y recursos

La mesa conserva las URL de imagen de la baraja, incluidas las ya resueltas por el editor cuando faltan en la carta, y aprovecha la caché HTTP del navegador. Un registro acotado de URL ya cargadas evita repetir precargas desde el editor y la mesa. El registro guarda metadatos durante un máximo de 30 minutos, con hasta 1.024 URL, y no duplica los archivos de imagen. El navegador decide cuándo conservar o expulsar los recursos.

En Playtest se omiten las precargas especulativas de biblioteca en segundo plano. Las imágenes visibles y las primeras cartas de una biblioteca revelada siguen cargándose. Las imágenes externas pueden generar tráfico hacia su proveedor cuando falten en la caché del navegador.

## Sustitución de las operaciones online

| Operaciones de la mesa | Implementación local |
| --- | --- |
| Inicio, barajado y mulligan | `playtest-deck.ts` y `PlaytestService.mulligan` |
| `card.moved`, `cards.moved`, `zone.*`, `library.*` | `playtest-zone-operations.ts` |
| `card.*`, `cards.position.changed`, `battlefield.untap_all` | `playtest-card-operations.ts` |
| `arrow.*`, `attachment.*`, `battlefield_stack.*`, `stack.*`, `helper.*` | `playtest-relations.ts` |
| Vida, daño de comandante, contadores, turno y fin de partida | `PlaytestService` |
| Tiradas y registro | Tirada compartida de la interfaz y `playtest-log.ts` |
| Carga de zonas y acciones de mesa | `GameTableStore` y `GameTableZoneActionsService` usan el estado local |

El servicio reutiliza los modelos y los componentes de la mesa. Las operaciones online conservan su transporte habitual. En Playtest no hay WebSocket, sondeo, comandos HTTP, sincronización entre jugadores ni funciones de sala, denuncias o votaciones online.

## Reutilización y código local

- Se reutilizan `GameTableComponent`, la vista square, el battlefield, sus controles de zoom, DnD, menús contextuales, paneles de zonas, vista de cartas, modales y registro de acciones. El tapete y las fundas proceden de la baraja.
- También se reutilizan los modelos `GameSnapshot` y `GameCardInstance`, las mutaciones de snapshot, las reglas de mulligan de la mesa, los selectores de cartas y los controles de selección. La interfaz compartida oculta las opciones exclusivas de partidas online cuando está en Playtest.
- `PlaytestService` coordina los comandos locales. Los módulos `playtest-zone-operations`, `playtest-card-operations` y `playtest-relations` aplican los cambios de zonas, cartas y relaciones. `playtest-deck` prepara la mesa y sus fichas, y `playtest-log` adapta los eventos al registro existente.
- `PlaytestLaunchService`, `PlaytestPersistenceService` y el guard gestionan el inicio, la única sesión guardada y la recuperación por URL. El arranque de la aplicación aplaza la autenticación online al abrir una URL local válida. El modal de configuración reutiliza los controles de formulario existentes.

## Límites

La mesa sigue siendo manual. No interpreta reglas de cartas, prioridades ni jugadas legales. Antes de empezar se elige el tipo de mulligan y si el primero es gratis. Cada lanzamiento genera una URL `/playtest/:id`. El estado se guarda en `localStorage` para el usuario y navegador actuales. Una URL sin sesión válida muestra el 404 de la aplicación. La comprobación ocurre en el navegador y no determina el estado HTTP de la respuesta inicial.

Se conserva una partida por usuario en el navegador. Empezar otra reemplaza la anterior. Abandonar la mesa o conceder elimina la partida y su URL muestra el 404. Cerrar la pestaña o recargar conserva la partida; reiniciar conserva su URL con una partida nueva. Una pestaña con una partida descartada o reemplazada no puede sobrescribir el estado guardado. Si el almacenamiento está bloqueado o lleno, la partida continúa en memoria y se muestra un aviso. Los gestos en curso y los menús abiertos no se recuperan.

La home muestra la partida guardada del usuario con su baraja, comandantes e identidad de color. Continuar recupera el estado local y Eliminar borra la sesión. Si la partida está abierta en otra pestaña, esta se cierra al detectar que se ha eliminado o reemplazado.

Se necesita iniciar una partida desde una baraja cargada. Al recuperar una URL válida se usa la identidad guardada en el navegador para acceder únicamente a la partida local. Al salir hacia otras páginas se restaura la autenticación habitual. Las imágenes de cartas pueden cargarse desde su origen habitual.

## Verificación

Desde `frontend`, ejecutar `npm test -- --watch=false`, `npm run build` y `npx playwright test e2e/playtest-local.spec.ts --project=chromium --workers=1`. La prueba de navegador comprueba la entrada, el mulligan, el robo, la consulta de biblioteca, la creación de fichas, el arrastre y la recuperación al recargar. Comprueba también que el juego no abre WebSockets ni solicita datos de partidas, barajas o cartas al backend.
