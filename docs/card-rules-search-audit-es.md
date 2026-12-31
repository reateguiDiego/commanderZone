# Búsqueda de habilidades en castellano

Revisión de `/cards` en la rama `backend-imports`, commit `a68338d7`. El catálogo local contiene 44.299 ediciones en castellano. La revisión cubre 78 búsquedas de 74 términos en inglés, incluidas variantes verbales y controles. Los términos de la tabla son candidatos de búsqueda. Algunos requieren comprobar su traducción antes de añadir equivalencias.

## Segunda medición con las caras corregidas y las traducciones recuperadas

Se repitieron las búsquedas en una copia aislada de PostgreSQL 16 con las mismas 473.925 cartas, 473.926 filas de idioma y 435.188 entradas del buscador. Se copiaron las columnas que usa la selección de resultados y se aplicaron los nuevos índices sobre el texto decodificado. Para recuperar las traducciones se extrajeron el identificador, el idioma y el texto impreso del [archivo de Scryfall del 30 de diciembre de 2026](https://data.scryfall.io/all-cards/all-cards-20261230102443.jsonl.gz). El comando `printed-text-backfill --only-missing` actualizó 330.828 filas. De las 44.299 ediciones en castellano, 40.886 tienen ahora texto impreso en el campo principal y 916 tienen texto en las caras.

La columna **ES recuperado** recoge las 78 consultas por subcadena después de ambos cambios. En 21 de las 23 consultas iniciales aumentó el total. Los controles `indestructible` y `ninjutsu` mantuvieron sus recuentos.

| Búsqueda | Inicial | Solo caras corregidas | Con traducciones |
|---|---:|---:|---:|
| Daña primero | 0 | 12 | 301 |
| Daña dos veces | 0 | 7 | 107 |
| Vínculo vital | 0 | 35 | 644 |
| Ciclo | 0 | 0 | 386 |
| Estímulo | 0 | 0 | 199 |
| Vuela | 136 | 136 | 2.602 |
| Aterrizaje | 196 | 196 | 198 |

Con palabras completas y modo OR, «daña primero» o «dañar primero» devuelve 587 cartas, «daña dos veces» o «dañar dos veces» devuelve 283 y «vuela» o «volar» devuelve 3.635. Los dos resultados adicionales de «aterrizaje» contienen la expresión «aterrizaje forzoso» en *Crash Landing* y *Commander Sofia Daguerre*. La consulta en inglés `landfall` sigue dando 211.

## Qué se comprobó en la revisión inicial

- El importador anterior guardaba el texto Oracle en inglés para las ediciones en castellano. El nuevo importador conserva también `printed_text`. El catálogo local todavía carece de esa columna. Para probar el código del commit se usó una vista temporal de `card_print_locale` con `printed_text` nulo. La vista solo existió durante la sesión de prueba.
- Se ejecutaron 23 búsquedas en castellano con `buildSearchFilters` y `searchOrderedCards`, con el índice de búsqueda de castellano, orden por nombre y búsqueda por subcadena. El último campo de la tabla es el total de la consulta. El guion indica que solo se analizó el catálogo.
- Los textos de las caras ya están disponibles en el catálogo. En una segunda comprobación se extrajo `printed_text` de cada cara con `json_array_elements` y se contaron los nombres distintos que contenían la palabra completa. Esto permite detectar coincidencias que el filtro SQL pierde antes de leer la cara.
- Se contrastaron ejemplos de 22 búsquedas con las primeras páginas de la API de Scryfall. El filtro `lang:es` selecciona ediciones en castellano. Los resultados dependen del catálogo, la legalidad y las ediciones disponibles.

## Hallazgos

**Texto impreso ausente.** [Absorber vis](https://api.scryfall.com/cards/2f3b2799-6689-4afd-ad05-6ed0d379d290) tiene ciclo y [Viaje de Aang](https://api.scryfall.com/cards/981db40f-809f-4693-8572-cc603391a9ff) tiene estímulo. Ambas ediciones están en la base local. Sus consultas devuelven cero. Recuperar el texto impreso del catálogo existente con `printed-text-backfill` permite buscar estas expresiones y otras sin crear una lista manual de traducciones.

**Caracteres escapados.** El filtro previo usa `card_faces::text`. En el catálogo hay caras que contienen `Da\u00f1a primero` y `V\u00ednculo vital`. Al leer el campo JSON se recuperan las letras originales. La búsqueda de las tres expresiones «daña primero», «daña dos veces» y «vínculo vital» devuelve cero aunque hay 12, 7 y 35 coincidencias respectivamente al extraer el texto. El índice debe usar el texto decodificado o una representación equivalente. [Consulta de reglas](../web-api/card_rules_search.go)

**Habilidades y menciones.** Una búsqueda por texto también encuentra cartas que conceden o mencionan una habilidad. Por ejemplo, en el catálogo local `flash` pasa de 957 a 721 al activar la coincidencia exacta. `ward` pasa de 376 a 320. Las traducciones deben distinguir `flash` de `flashback` y `ward` de `toward`. El campo `keywords` tampoco cubre todas las menciones. Hay 3.654 resultados de `flying` con edición castellana seleccionada, de los que 2.559 llevan la palabra clave `Flying`.

**Variantes de redacción.** [Aang, nómada del aire](https://api.scryfall.com/cards/925f7e9f-ce97-4f84-ab6b-064ba2c421fb) usa «vuela». Otras cartas usan «volar». [Cantaesporas adaptativa](https://api.scryfall.com/cards/e7ba79ec-29f7-43ff-a1da-91a4ee21efb6) usa «prolifera». Conviene probar las formas conjugadas y el infinitivo por separado. Una equivalencia automática con el inglés solo es apropiada cuando el término identifica la misma habilidad.

## Resultados locales

- **EN** cuenta cartas del índice de castellano con la subcadena en el texto Oracle de la edición seleccionada. **EN exacto** exige palabras completas. **EN exacto en ES** restringe ese último recuento a las ediciones seleccionadas que están en castellano. Esta columna sirve para dimensionar el problema.
- **Caras ES** cuenta nombres distintos con la expresión completa en el texto impreso de alguna cara en castellano, tras decodificar el JSON y quitar tildes. **Consulta ES** usa el código del commit y las condiciones descritas arriba. La búsqueda incluye otras lenguas, subcadenas y la equivalencia específica de `aterrizaje`.
- El índice puede seleccionar una edición en inglés cuando falta la castellana. Los recuentos en inglés sirven de referencia y pueden diferir de los resultados de una búsqueda literal en castellano.

| Inglés | Castellano | EN | EN exacto | EN exacto en ES | Caras ES | Consulta ES | ES recuperado |
|---|---|---:|---:|---:|---:|---:|---:|
| flying | volar | 4710 | 4710 | 3654 | 43 | 161 | 3647 |
| flying | vuela | 4710 | 4710 | 3654 | 136 | 136 | 2602 |
| haste | prisa | 1663 | 1663 | 1385 | 41 | 42 | 1376 |
| trample | arrolla | 1675 | 1675 | 1335 | 52 | 70 | 1331 |
| trample | arrollar | 1675 | 1675 | 1335 | 22 | — | 581 |
| vigilance | vigilancia | 1165 | 1165 | 992 | 58 | 58 | 990 |
| enchant | encantar | 3057 | 1330 | 913 | 21 | — | 906 |
| lifelink | vínculo vital | 716 | 716 | 644 | 35 | 0 | 644 |
| flash | destello | 957 | 721 | 611 | 16 | 16 | 609 |
| equip | equipar | 952 | 656 | 579 | 16 | — | 580 |
| reach | alcance | 676 | 675 | 568 | 14 | 14 | 630 |
| menace | amenaza | 680 | 680 | 565 | 32 | 32 | 551 |
| first strike | dañar primero | 800 | 800 | 561 | 6 | — | 333 |
| first strike | daña primero | 800 | 800 | 561 | 12 | 0 | 301 |
| deathtouch | toque mortal | 585 | 585 | 525 | 22 | 22 | 523 |
| indestructible | indestructible | 535 | 535 | 469 | 19 | 535 | 535 |
| scry | adivina | 447 | 446 | 417 | 11 | — | 415 |
| hexproof | antimaleficio | 350 | 350 | 313 | 14 | 14 | 308 |
| mill | muele | 606 | 353 | 306 | 31 | — | 324 |
| double strike | dañar dos veces | 320 | 320 | 283 | 11 | — | 191 |
| double strike | daña dos veces | 320 | 320 | 283 | 7 | 0 | 107 |
| defender | defensor | 378 | 378 | 274 | 21 | 21 | 558 |
| ward | rebatir | 376 | 320 | 274 | 20 | 20 | 274 |
| surveil | escruta | 294 | 290 | 272 | 10 | 10 | 254 |
| cycling | ciclo | 414 | 314 | 251 | 0 | 0 | 386 |
| transform | transformar | 391 | 240 | 236 | 10 | — | 30 |
| landfall | aterrizaje | 211 | 211 | 196 | 4 | 196 | 198 |
| protection | protección | 364 | 364 | 194 | 3 | — | 195 |
| flashback | retrospectiva | 242 | 242 | 187 | 1 | 1 | 185 |
| kicker | estímulo | 257 | 238 | 183 | 0 | 0 | 199 |
| crew | tripular | 233 | 205 | 176 | 7 | — | 174 |
| regenerate | regenerar | 421 | 272 | 132 | 0 | — | 1 |
| devoid | vacío | 133 | 133 | 126 | 1 | — | 170 |
| convoke | convocar | 119 | 119 | 112 | 3 | 3 | 112 |
| prowess | destreza | 116 | 116 | 102 | 10 | — | 103 |
| investigate | investiga | 144 | 141 | 96 | 6 | — | 166 |
| proliferate | proliferar | 100 | 100 | 92 | 0 | — | 23 |
| partner | camarada | 133 | 133 | 84 | 0 | — | 87 |
| delirium | delirio | 74 | 74 | 72 | 3 | — | 72 |
| changeling | cambiaformas | 73 | 73 | 72 | 0 | — | 72 |
| suspend | suspender | 102 | 88 | 66 | 0 | — | 66 |
| morph | metamorfosis | 189 | 156 | 66 | 0 | — | 97 |
| unearth | desenterrar | 67 | 66 | 60 | 0 | — | 60 |
| infect | infectar | 68 | 62 | 60 | 0 | — | 61 |
| affinity | afinidad | 82 | 82 | 59 | 0 | — | 44 |
| toxic | tóxico | 66 | 65 | 59 | 0 | — | 64 |
| madness | demencia | 65 | 65 | 58 | 1 | — | 59 |
| foretell | profetizar | 58 | 58 | 52 | 0 | — | 52 |
| cascade | cascada | 54 | 54 | 47 | 0 | — | 56 |
| raid | incursión | 48 | 47 | 45 | 0 | — | 62 |
| fear | miedo | 83 | 79 | 45 | 4 | — | 50 |
| heroic | heroísmo | 45 | 45 | 44 | 0 | — | 46 |
| threshold | umbral | 109 | 109 | 41 | 3 | — | 40 |
| intimidate | intimidar | 40 | 40 | 40 | 2 | — | 41 |
| domain | dominio | 58 | 58 | 39 | 0 | — | 158 |
| wither | debilitar | 39 | 39 | 38 | 0 | — | 38 |
| rebound | rebote | 39 | 39 | 38 | 1 | — | 39 |
| exalted | exaltado | 43 | 43 | 37 | 0 | — | 37 |
| ninjutsu | ninjutsu | 39 | 39 | 37 | 0 | 39 | 39 |
| storm | tormenta | 78 | 62 | 36 | 0 | — | 125 |
| goad | incita | 88 | 59 | 36 | 0 | — | 63 |
| mutate | mutación | 38 | 35 | 35 | 0 | — | 37 |
| fight | lucha | 161 | 38 | 34 | 9 | — | 131 |
| escape | escapatoria | 41 | 40 | 33 | 1 | — | 34 |
| constellation | constelación | 35 | 35 | 33 | 0 | — | 33 |
| persist | persistir | 34 | 33 | 32 | 1 | — | 32 |
| magecraft | hechicería | 31 | 31 | 29 | 2 | — | 30 |
| delve | excavar | 29 | 29 | 28 | 0 | — | 28 |
| morbid | necrario | 31 | 31 | 28 | 0 | — | 28 |
| undying | resiliencia | 29 | 29 | 25 | 0 | — | 25 |
| enrage | enfurecer | 26 | 25 | 24 | 1 | — | 24 |
| shadow | desvanecerse | 71 | 66 | 19 | 0 | — | 16 |
| skulk | escurridizo | 21 | 21 | 16 | 2 | — | 24 |
| extort | extorsionar | 19 | 18 | 16 | 1 | — | 17 |
| flanking | flanquea | 33 | 33 | 10 | 0 | — | 12 |
| explore | explora | 58 | 5 | 5 | 2 | — | 105 |
| vigor | vigor | 1 | 1 | 1 | 0 | — | 44 |
| phasing | cambio de fase | 16 | 16 | 0 | 0 | — | 1 |

## Reproducción

Para comprobar un término en el buscador usar `/cards/search?lang=es&sort=name_asc&page=1&limit=20&oracleTextA=vuela&oracleTextMode=and`. Añadir `oracleTextExact=true` para comparar palabras completas. Para medir el caso de la ñ en la base local se puede ejecutar esta consulta de solo lectura.

```sql
SELECT count(DISTINCT c.normalized_name) FILTER (
         WHERE lower(immutable_unaccent(c.card_faces::text)) LIKE '%dana primero%'
       ) AS coincidencias_json,
       count(DISTINCT c.normalized_name) FILTER (
         WHERE lower(immutable_unaccent(f->>'printed_text')) LIKE '%dana primero%'
       ) AS coincidencias_texto
FROM card c
CROSS JOIN LATERAL json_array_elements(c.card_faces) AS f
WHERE c.lang='es';
```

El resultado local fue 0 en el JSON y 12 en el texto. El [nuevo índice](../web-api/migrations/20261230111000.json) usa el texto decodificado y la [consulta de reglas](../web-api/card_rules_search.go) comprueba cada campo por separado. Para verificar las traducciones se pueden consultar las ediciones de [flying](https://scryfall.com/search?q=o%3Aflying+lang%3Aes), [first strike](https://scryfall.com/search?q=o%3A%22first+strike%22+lang%3Aes), [ward](https://scryfall.com/search?q=o%3Award+lang%3Aes) y [cycling](https://scryfall.com/search?q=o%3Acycling+lang%3Aes).
