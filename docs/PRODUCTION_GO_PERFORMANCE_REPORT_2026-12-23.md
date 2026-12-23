# Informe de rendimiento y plan de optimización de producción

**Fecha:** 23 de diciembre de 2026  
**Sistema:** CommanderZone, tras la migración del backend a Go  
**Alcance:** navegación autenticada, capacidad de infraestructura y preparación de pruebas de gameplay.

## 1. Resumen ejecutivo

La migración a Go ha reducido el consumo observado de la API a aproximadamente 11–18 MiB de RAM durante las pruebas de navegación superadas. El límite validado con la configuración actual es de 100 usuarios virtuales simultáneos durante diez minutos de carga sostenida. A 200 usuarios, PostgreSQL alcanza su límite de CPU, el pool se satura y el supervisor interrumpe la prueba.

La prioridad es reducir el trabajo de PostgreSQL por navegación. Las métricas identifican la localización de cartas, la presencia y las consultas de listados de mazos como las principales oportunidades recurrentes. La capacidad de gameplay deberá medirse por separado con la versión actual de producción.

## 2. Infraestructura y estado operativo

Servidor con dos CPU. Los límites indicados son máximos por contenedor y comparten la capacidad física del host.

| Servicio | CPU anterior | CPU actual | Límite RAM |
|---|---:|---:|---:|
| API Go | 1,50 | 0,75 | 1.200 MiB |
| PostgreSQL 16 | 1,00 | 1,50 | 2 GiB |
| Gameplay runtime Go | 1,00 | 1,00 | 512 MiB |
| Mercure | 0,30 | 0,30 | 256 MiB |

La API utiliza un pool PostgreSQL de 12 conexiones máximas y dos mínimas. Los workers también utilizan conexiones a la base de datos. El cambio de CPU se aplicó sin reiniciar contenedores. El archivo docker-compose.api-capacity.yml local contiene los nuevos límites y está pendiente de commit e incorporación a producción mediante el flujo habitual de despliegue.

Tras la prueba de 200 usuarios, la API y PostgreSQL recuperaron su estado healthy, con cero reinicios, y /readyz respondió HTTP 200.

Los tres monitores de capacidad están pausados por el operador durante la campaña de pruebas. El colector continúa activo y el monitor de disponibilidad Health debe permanecer activo.

## 3. Metodología y resultados

Las pruebas se ejecutaron con k6 desde Windows contra https://api.commanderzone.com y con capturas del servidor mediante SSH. El escenario de navegación realiza diez peticiones por iteración autenticada y una pausa de un segundo. Las fases de carga incluyen un minuto de subida y otro de reducción gradual, además del tiempo de autenticación inicial.

Se utilizaron 500 cuentas de prueba y 500 mazos Commander privados válidos. Cada mazo contiene un comandante y 99 tierras básicas. Esta distribución facilita la comparación, pero representa una colección de mazos pequeña y cartas compartidas entre cuentas. Se necesita una segunda prueba con colecciones y comandantes variados.

| Usuarios | Configuración | Carga sostenida prevista | Peticiones | Req/s | Media ms | p95 ms | p99 ms | Errores HTTP | Resultado |
|---:|---|---:|---:|---:|---:|---:|---:|---:|---|
| 10 | CPU anterior | 5 min | 22.390 | 52,4 | 60,8 | 99,4 | 128,9 | 0% | Superada |
| 50 | CPU anterior | 10 min | 215.160 | 287,4 | 53,3 | 91,8 | 146,7 | 0% | Superada |
| 100 | CPU anterior | 10 min | 16.908 | 99,3 | 395,9 | 1.890,4 | 3.045,5 | 3,838% | Interrumpida |
| 100 | CPU actual | 10 min | 382.420 | 482,6 | 72,5 | 145,3 | 298,7 | 0,00052% | Superada |
| 200 | CPU actual | 10 min | 23.301 | 94,8 | 500,4 | 2.362,6 | 3.050,0 | 3,536% | Interrumpida |

Los valores globales incluyen las muestras HTTP de preparación y navegación. Las tasas de las fases interrumpidas corresponden a su duración parcial. La prueba de 100 usuarios con CPU actual registró 38.232 iteraciones completas y dos errores HTTP entre 382.420 peticiones. El p95 global cayó aproximadamente un 92,3% respecto al intento anterior.

El supervisor detuvo las fases fallidas por latencias de lecturas ligeras y errores HTTP superiores al 2%. El objetivo de cada endpoint de navegación durante la fase estable es p95 inferior a 500 ms, p99 inferior a 1.000 ms y errores inferiores al 1%.

## 4. Diagnóstico de la base de datos

### 4.1. Pool PostgreSQL

| Fase | Adquisiciones con pool vacío (delta) | Adquisiciones canceladas (delta) | Tiempo acumulado de adquisición |
|---|---:|---:|---:|
| 10 | 7 | 0 | 227 ms |
| 50 | 69.137 | 0 | 271.804 ms |
| 100 anterior | 29.217 | 479 | 4.627.394 ms |
| 100 actual | 424.446 | 0 | 3.776.262 ms |
| 200 actual | 41.808 | 543 | 9.142.505 ms |

El tiempo de adquisición es acumulado entre peticiones concurrentes y comprende todas las adquisiciones. Las fases tienen distintas duraciones, por lo que estos contadores deben analizarse como tasas y con histogramas, además de los totales.

A 200 usuarios se observó PostgreSQL cerca del 149,44% de CPU (límite 150%) y ocupación completa del pool de 12 conexiones. La API llegó aproximadamente a 26 MiB de RAM en una muestra. Durante los 100 usuarios superados, las muestras del host se mantuvieron en su mayoría alrededor del 75–82% de CPU y el pool no registró cancelaciones nuevas.

### 4.2. Consultas SQL principales

Datos de pg_stat_statements para la prueba superada de 100 usuarios con CPU actual.

| Consulta | Llamadas | Tiempo acumulado | Media |
|---|---:|---:|---:|
| Localización de cartas | 76.464 | 230.078 ms | 3,01 ms |
| Identidad requerida de perfiles de combos | 47 | 71.590 ms | 1.523,19 ms |
| Presencia y visita diaria | 382.409 | 59.735 ms | 0,16 ms |
| Revisiones de caché comunitaria | 76.548 | 33.240 ms | 0,43 ms |
| Comandantes del listado de mazos | 38.232 | 29.191 ms | 0,76 ms |
| Vistas aleatorias del catálogo | 46 | 18.322 ms | 398,31 ms |
| Snapshots de análisis del listado | 38.232 | 15.362 ms | 0,40 ms |
| Resumen de identidad de mazos | 38.232 | 12.308 ms | 0,32 ms |

Estos tiempos son de ejecución SQL acumulada; incluyen actividad concurrente de producción y no equivalen a tiempo de CPU exclusivo ni a latencia HTTP. Las consultas de perfiles de combos y vistas aleatorias deben atribuirse por ruta antes de intervenir, ya que el escenario de navegación no ejecuta explícitamente el análisis avanzado.

La revisión del código confirma que deckList llama a loadCardViews para el idioma del usuario y vuelve a llamarlo para inglés, incluso cuando ambos son inglés. loadCardViewsFrom aplica una consulta de localización con varios joins laterales y materialización JSON. recordActivity consulta last_seen_at y la visita diaria antes de cada lectura autenticada, aunque la actualización esté limitada a una ventana de 30 segundos. cachedCommunityRead consulta revisiones SQL antes de comprobar la caché.

### 4.3. Latencia por endpoint

| Endpoint | p95 a 50 usuarios | p95 a 100 usuarios | p95 a 200 usuarios (parcial) |
|---|---:|---:|---:|
| /decks | 167 ms | 305 ms | 3.052 ms |
| /decks/summary | 68 ms | 100 ms | 1.598 ms |
| /community | 111 ms | 143 ms | 2.314 ms |
| /community/decks | 68 ms | 93 ms | 1.350 ms |
| /rooms | 71 ms | 124 ms | 2.384 ms |
| /me | 70 ms | 105 ms | 2.471 ms |
| /friends/summary | 65 ms | 93 ms | 1.040 ms |
| /messages/summary | 64 ms | 92 ms | 1.228 ms |

La degradación general a 200 usuarios es consistente con contención de un recurso compartido. El listado de mazos presenta el mayor p95 de las lecturas repetidas a 100 usuarios y debe abordarse primero.

## 5. Plan de optimización

### Fase 1. Localización de cartas y listado de mazos (prioridad máxima)

Archivos: web-api/card_details.go, web-api/deck_reads.go, web-api/deck_details.go y consumidores de loadCardViews.

- Evitar la segunda consulta en inglés cuando el idioma solicitado ya es inglés. Resolver el tipo canónico junto con la vista localizada cuando sea viable.
- Deduplicar los identificadores de cartas antes de consultar y evitar consultas con listas vacías.
- Implementar una caché acotada de vistas de carta por identificador, idioma, variante de identidad y revisión de catálogo. Compartir consultas simultáneas mediante singleflight o el mecanismo equivalente existente.
- Asegurar la aislamiento de datos mutables. Los consumidores modifican mapas y caras de las cartas; cada respuesta debe recibir una copia independiente o usar una representación inmutable.
- Invalidar por revisión después de importaciones y cambios de localización. Mantener el comportamiento de imágenes, nombres, cartas de doble cara y tipos en inglés.
- Reducir columnas de SQL y JSON cuando el resumen del comandante no necesita el objeto completo. Conservar paginación, filtros, ordenación, brackets, permisos y contrato OpenAPI.
- Capturar EXPLAIN (ANALYZE, BUFFERS) en local con datos representativos antes de ajustar índices. Evaluar accesos por impresión, set_code, collector_number, normalized_name e idioma.

Objetivo de aceptación: reducir al menos un 70% las ejecuciones de la consulta de localización bajo el mismo escenario de 100 usuarios; p95 de /decks inferior a 200 ms como objetivo de optimización y siempre inferior a 500 ms. Mantener resultados equivalentes para mazos con comandantes únicos y compartidos, idiomas diferentes y paginación.

### Fase 2. Presencia y sesiones

Archivos: web-api/activity.go, web-api/main.go, web-api/auth_session.go y rutas de logout y suplantación.

- Mantener un estado de frescura por usuario durante la ventana existente de 30 segundos, con tamaño máximo y expiración. Compartir actualizaciones concurrentes.
- Registrar la visita diaria de forma idempotente y conservar la semántica UTC. Invalidar la entrada al cerrar sesión, eliminar cuentas, cambiar contexto de suplantación o producirse cambios que afecten a la presencia.
- Mantener la transición online/offline, la publicación Mercure y la política de privacidad de IP. La caché deberá tratar el fallo de persistencia como operación no confirmada.
- Separar la comprobación de cuenta/suspensión de la optimización de presencia para preservar los controles de autorización vigentes.

Objetivo: reducir al menos un 90% las consultas de comprobación de actividad durante navegación sostenida. Tests de concurrencia, cambio de día, expiración, logout, suplantación y recuperación ante errores.

### Fase 3. Comunidad y revisiones

Archivos: web-api/community_cache.go, web-api/community_discovery.go y web-api/deck_combo_analysis.go.

- Agrupar y reutilizar las revisiones de caché durante ventanas cortas, con invalidación tras escrituras confirmadas de mazos, perfiles y catálogo.
- Mantener coherencia entre procesos de mantenimiento y API. Verificar el funcionamiento con una actualización externa de PostgreSQL.
- Precalcular o cachear las vistas aleatorias del catálogo y los perfiles derivados; evitar repetir ORDER BY random() para miles de cartas en cada lectura.
- Investigar los planes de la consulta de identidad de combos. Evaluar una representación derivada indexable de identidades requeridas y su mantenimiento al reconstruir perfiles.
- Mantener métricas de aciertos, fallos, regeneraciones y duración de cada tipo de caché.

Objetivo: menos consultas de revisión por navegación y eliminación de ráfagas de recomputaciones. Las pruebas deben conservar la visibilidad de mazos públicos/privados, likedByViewer y la actualización de los datos derivados.

### Fase 4. PostgreSQL, conexiones y protección frente a saturación

- Medir por ruta el tiempo de adquisición, la ejecución de SQL, la serialización y el retorno HTTP. Incorporar contadores de adquisiciones totales y de espera, histogramas y deltas por intervalo.
- Identificar las transacciones que mantienen conexiones ocupadas durante trabajo externo o serialización. Reducir su duración y comprobar que las filas se cierran correctamente.
- Comparar los planes SQL con las estadísticas, índices y buffers del catálogo. Aplicar ajustes de índices y mantenimiento únicamente cuando las medidas lo justifiquen.
- Probar tamaños de pool de 8, 12 y 16 conexiones tras reducir consultas. Seleccionar el valor que maximice throughput y reduzca p95 sin provocar contención adicional.
- Mantener inicialmente la distribución actual de CPU. Comparar alternativas mediante un único cambio por prueba.
- Medir el coste de autenticación concurrente. Mantener el trabajo criptográfico y los controles de bloqueo; evaluar límites de concurrencia y reutilización del mecanismo de refresh para evitar sobrecargar la API durante grandes oleadas de login.
- Reducir el coste del propio muestreo de pg_stat_statements durante carga, capturando snapshots completos antes y después y agregados ligeros durante la prueba.

Objetivo: cero adquisiciones canceladas durante fases superadas, sin reinicios ni deadlocks, y reducción verificada del tiempo de espera del pool.

### Fase 5. Validación de rendimiento y experiencia de navegación

1. Ejecutar localmente tests Go, go vet y tests de integración con PostgreSQL 16 y catálogo representativo. Medir paridad del JSON por endpoint y regresión de latencias.
2. Desplegar cada bloque validado y repetir 10, 50 y 100 usuarios con el mismo escenario. Comparar consultas por iteración, peticiones/s, p95/p99, errores y recursos.
3. Medir escalones adicionales de 125 y 150 usuarios antes de repetir 200. Extender la lista de fases permitidas del lanzador si se usan estos escalones.
4. Si 200 pasa los umbrales, avanzar a 300 y 500. Ejecutar una prueba prolongada de al menos 30 minutos sobre el mayor escalón superado.
5. Conservar el escenario de navegación original como comparador. Añadir una prueba de navegación real en navegador para medir cache hits del frontend, peticiones por transición y carga de paneles bajo uso normal.
6. Ejecutar escenarios de búsqueda de cartas, detalle de mazo, editor, análisis avanzado y tráfico mixto con colecciones distintas, sin mezclar los resultados de perfiles de carga.
7. Si se modifica frontend, ejecutar npm test y npm run build, y probar los flujos en navegador.

### Fase 6. Gameplay y tráfico mixto

Validar primero una partida funcional autenticada, incluido mulligan generoso, operaciones de zonas, comandos, reconexión y cierre. Ejecutar después la escalera de capacidad desde el generador externo.

| Partidas simultáneas | Jugadores | Duración |
|---:|---:|---:|
| 10 | 40 | 10 min |
| 25 | 100 | 10 min |
| 50 | 200 | 10 min |
| 75 | 300 | 10 min |
| 125 | 500 | 10 min |

Mantener cuatro conexiones por partida y una frecuencia inicial de un comando cada dos segundos. Medir ack p95 inferior a 200 ms, p99 inferior a 500 ms, error inferior al 0,1%, resync inferior al 0,5%, conexión p95 inferior a 1.500 ms, comandos confirmados y ausencia de saturación de colas. Repetir el mayor escalón superado con navegación web representativa en paralelo.

## 6. Monitorización y criterios de escalado

Los umbrales actuales de presencia son 70/85/100 usuarios web recientes; para partidas activas son 15/20/25. El colector usa una ventana de cinco minutos como aproximación de presencia y exige cinco muestras consecutivas. Un incremento de cola llena del runtime activa el nivel crítico de inmediato. Una muestra ausente o antigua produce HTTP 503 en los tres monitores.

La prueba superada de 100 usuarios provocó una alerta crítica legítima: se contabilizaron 102 usuarios web recientes y se superó durante cinco muestras el umbral preventivo de CPU del 70%. La presencia siguió alta al terminar por efecto de su ventana temporal.

Durante la campaña, mantener Health activo y Capacity pausados temporalmente. Al finalizar:

- Calibrar límites de usuarios y partidas con el mayor escalón superado y confirmado con tráfico mixto. Como punto de partida usar el 70%, 85% y 95% de la capacidad sostenible medida.
- Mantener CPU y RAM del host en 70/80/90%; pool y colas en 70/85/95%, y añadir métricas de espera y p95/p99 HTTP.
- Añadir indicadores del consumo respecto a la cuota de PostgreSQL y del runtime, y alertas de errores sostenidos, reinicios y antigüedad de muestras.
- Validar aviso preventivo, warning, crítico y recuperación por email y notificación móvil con UptimeRobot.
- Mantener las rutas de salud y capacidad compatibles con GET y HEAD.

La decisión de escalado debe considerar las latencias, el consumo durante carga sostenida, el margen para gameplay y mantenimiento, y la mezcla de tráfico. Si las optimizaciones y redistribución alcanzan los límites físicos con ese tráfico, el siguiente paso será ampliar CPU del host o separar PostgreSQL, evaluando el coste y la mejora con el mismo escenario.

## 7. Orden de ejecución

| Orden | Trabajo | Dependencia |
|---:|---|---|
| 1 | Localización de cartas y listados de mazos | Ninguna |
| 2 | Presencia y sesiones | Validación de fase 1 |
| 3 | Comunidad y revisiones | Validación de fase 2 |
| 4 | Pool, SQL e instrumentación | Reducción de consultas verificada |
| 5 | Escalera web y navegación real | Fases 1–4 |
| 6 | Escalera gameplay y tráfico mixto | Validación funcional |
| 7 | Recalibración de alertas y limpieza de fixtures | Capacidad sostenible medida |

Los 500 usuarios y mazos de prueba deben conservarse durante la campaña. Una vez terminadas las pruebas, verificar que no tienen partidas activas y eliminar solamente sus recursos mediante el procedimiento de limpieza autorizado.

## 8. Evidencias

Informes generados localmente en reports/load-tests (fuera de los artefactos versionados habituales):

- [10 usuarios](../reports/load-tests/czlt-20261223-111907/users-10/summary.md)
- [50 usuarios](../reports/load-tests/czlt-20261223-112827/users-50/summary.md)
- [100 usuarios antes de redistribuir CPU](../reports/load-tests/czlt-20261223-114222/users-100/summary.md)
- [100 usuarios después de redistribuir CPU](../reports/load-tests/czlt-20261223-120621/users-100/summary.md)
- [200 usuarios](../reports/load-tests/czlt-20261223-122822/users-200/summary.md)

Cada carpeta conserva k6-summary.json, server-metrics-delta.json, snapshots de pg_stat_statements, sql-delta-summary.txt y watchdog.json. Los resultados completos permiten comparar cambios futuros sin depender de las observaciones puntuales durante la ejecución.
