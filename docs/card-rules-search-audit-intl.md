# Búsquedas de habilidades en nueve idiomas

Se probaron `landfall` y `flying` con los términos impresos de cada idioma en el backend del commit `558f2f2c`. La prueba usó una copia aislada de las columnas de búsqueda del catálogo local, con 473.925 cartas y 435.188 entradas del buscador. Se recuperaron 330.828 textos impresos mediante el identificador de edición y el idioma del [archivo de Scryfall del 30 de diciembre de 2026](https://data.scryfall.io/all-cards/all-cards-20261230102443.jsonl.gz).

Se ejecutó la selección de `/cards/search` con el índice de cada idioma, orden alfabético y sin filtros adicionales. Se compararon los conjuntos completos por `oracle_id`, con el nombre normalizado como respaldo para identificadores ausentes. **Faltan** indica cartas que solo aparecen en la referencia. **Extras** indica cartas que solo aparecen en la consulta local. Son diferencias de cobertura entre una búsqueda de texto y una referencia en inglés. Una carta puede mencionar una habilidad sin usar su nombre impreso.

## Landfall

La referencia usa `o:landfall lang:<idioma>` de Scryfall. Se recuperaron todas las páginas. El catálogo local coincide con esa referencia en seis idiomas. En chino simplificado y ruso faltan *Stone-Seeder Hierophant* y *Vinelasher Kudzu* en el conjunto local de ediciones de la referencia. En coreano falta *Courser of Kruphix*.

| Idioma | Término | Scryfall | Consulta | Faltan | Extras | Palabra completa |
|---|---|---:|---:|---:|---:|---:|
| Francés | toucheterre | [202](https://scryfall.com/search?q=o%3Alandfall+lang%3Afr) | 194 | 8 | 0 | 186 |
| Alemán | landung | [202](https://scryfall.com/search?q=o%3Alandfall+lang%3Ade) | 197 | 8 | 3 | 187 |
| Italiano | terraferma | [196](https://scryfall.com/search?q=o%3Alandfall+lang%3Ait) | 186 | 10 | 0 | 179 |
| Portugués | aterragem | [128](https://scryfall.com/search?q=o%3Alandfall+lang%3Apt) | 115 | 13 | 0 | 106 |
| Japonés | 上陸 | [202](https://scryfall.com/search?q=o%3Alandfall+lang%3Aja) | 195 | 8 | 1 | 187 |
| Chino simplificado | 地落 | [129](https://scryfall.com/search?q=o%3Alandfall+lang%3Azhs) | 115 | 14 | 0 | 107 |
| Chino tradicional | 地落 | [76](https://scryfall.com/search?q=o%3Alandfall+lang%3Azht) | 115 | 11 | 50 | 107 |
| Coreano | 대지력 | [67](https://scryfall.com/search?q=o%3Alandfall+lang%3Ako) | 0 | 67 | 0 | 0 |
| Ruso | землепад | [114](https://scryfall.com/search?q=o%3Alandfall+lang%3Aru) | 100 | 14 | 0 | 91 |

## Flying

La referencia procede del catálogo local. Se buscó la palabra completa `flying` en Oracle y se conservaron las cartas cuya edición seleccionada estaba en el idioma indicado. El buscador local de texto impreso también admite coincidencias en otras lenguas.

| Idioma | Término | Referencia local | Consulta | Faltan | Extras | Palabra completa |
|---|---|---:|---:|---:|---:|---:|
| Francés | vol | 3782 | 11507 | 44 | 7769 | 3721 |
| Alemán | fliegend | 3769 | 2978 | 798 | 7 | 2660 |
| Italiano | volare | 3695 | 3641 | 62 | 8 | 3613 |
| Portugués | voar | 2827 | 2814 | 25 | 12 | 2776 |
| Japonés | 飛行 | 3910 | 3894 | 31 | 15 | 2765 |
| Chino simplificado | 飞行 | 2860 | 2844 | 22 | 6 | 1994 |
| Chino tradicional | 飛行 | 1819 | 3894 | 6 | 2081 | 2765 |
| Coreano | 비행 | 1553 | 0 | 1553 | 0 | 0 |
| Ruso | полет | 2164 | 2163 | 9 | 8 | 1716 |

## Casos verificados

- **Coreano.** La descomposición NFD convertía las tres sílabas de `대지력` en siete caracteres. PostgreSQL conserva el texto impreso en forma compuesta. [foldSearch](../web-api/card_search.go) ahora recompone las sílabas con NFC después de eliminar los acentos. Las tablas conservan los resultados iniciales. La repetición con el código corregido recuperó 55 cartas para `대지력` y 1.537 para `비행`. Con palabras completas se obtuvieron 45 y 1.158, respectivamente.
- **Chino.** La búsqueda de `地落` recupera las mismas 115 cartas en las dos variantes. De ellas, 50 tienen texto coincidente en chino simplificado y carecen de edición en chino tradicional. El buscador reúne las coincidencias de todas las lenguas antes de elegir la edición que muestra.
- **Francés.** `vol` encuentra 11.507 cartas por subcadena. Con palabras completas baja a 3.721. El término es demasiado corto para comparar directamente ambas búsquedas.
- **Japonés, chino y coreano.** Los límites de palabra de la expresión regular pueden excluir una habilidad seguida de otra letra o carácter del mismo idioma. Por ejemplo, en japonés `飛行` pasa de 3.894 a 2.765.
- **Redacción antigua.** *Roaring Earth* aparece en las nueve referencias de `landfall`. El texto impreso describe la entrada de una tierra sin el nombre de la habilidad. En alemán, `Landung` también aparece en expresiones como `Bruchlandung`.

## Cartas de la referencia ausentes en la consulta de Landfall

- **Francés**. Druid Class; Greensleeves, Maro-Sorcerer; Maja, Bretagard Protector; Roaring Earth; Stone-Seeder Hierophant; Toggo, Goblin Weaponsmith; Trench Behemoth; Vinelasher Kudzu.
- **Alemán**. Druid Class; Greensleeves, Maro-Sorcerer; Maja, Bretagard Protector; Roaring Earth; Stone-Seeder Hierophant; Toggo, Goblin Weaponsmith; Trench Behemoth; Vinelasher Kudzu.
- **Italiano**. Courser of Kruphix; Druid Class; Greensleeves, Maro-Sorcerer; Maja, Bretagard Protector; Ondu Greathorn; Roaring Earth; Stone-Seeder Hierophant; Toggo, Goblin Weaponsmith; Trench Behemoth; Vinelasher Kudzu.
- **Portugués**. Aesi, Tyrant of Gyre Strait; Architect of the Untamed; Courser of Kruphix; Druid Class; Greensleeves, Maro-Sorcerer; Maja, Bretagard Protector; Omnath, Locus of the Roil; Primeval Bounty; Roaring Earth; Stone-Seeder Hierophant; Toggo, Goblin Weaponsmith; Trench Behemoth; Vinelasher Kudzu.
- **Japonés**. Druid Class; Greensleeves, Maro-Sorcerer; Maja, Bretagard Protector; Roaring Earth; Stone-Seeder Hierophant; Toggo, Goblin Weaponsmith; Trench Behemoth; Vinelasher Kudzu.
- **Chino simplificado**. Aesi, Tyrant of Gyre Strait; Architect of the Untamed; Courser of Kruphix; Druid Class; Evolution Sage; Greensleeves, Maro-Sorcerer; Maja, Bretagard Protector; Omnath, Locus of the Roil; Primeval Bounty; Roaring Earth; Stone-Seeder Hierophant; Toggo, Goblin Weaponsmith; Trench Behemoth; Vinelasher Kudzu.
- **Chino tradicional**. Aesi, Tyrant of Gyre Strait; Architect of the Untamed; Courser of Kruphix; Druid Class; Evolution Sage; Maja, Bretagard Protector; Omnath, Locus of the Roil; Primeval Bounty; Roaring Earth; Toggo, Goblin Weaponsmith; Trench Behemoth.
- **Coreano**. Akoum Firebird; Akoum Hellhound; Akoum Hellkite; Akoum Stonewaker; Architect of the Untamed; Belligerent Whiptail; Brushfire Elemental; Canopy Baloth; Canyon Jerboa; Courser of Kruphix; Dreadwurm; Druid Class; Embodiment of Fury; Embodiment of Insight; Emeria Shepherd; Evolution Sage; Fearless Fledgling; Felidar Retreat; Geyserfield Stalker; Grove Rumbler; Guardian of Tazeem; Guul Draz Overseer; Jaddi Offshoot; Kazandu Mammoth // Kazandu Valley; Kazandu Nectarpot; Lotus Cobra; Maja, Bretagard Protector; Makindi Ox; Makindi Sliderunner; Moraug, Fury of Akoum; Murasa Ranger; Nissa of Shadowed Boughs; Omnath, Locus of Creation; Omnath, Locus of Rage; Omnath, Locus of the Roil; Ondu Greathorn; Oran-Rief Hydra; Phylath, World Sculptor; Primeval Bounty; Prowling Felidar; Retreat to Coralhelm; Retreat to Emeria; Retreat to Hagra; Retreat to Kazandu; Retreat to Valakut; Roaring Earth; Ruin Crab; Scute Swarm; Scythe Leopard; Skyclave Geopede; Skyclave Pick-Axe; Skyclave Shade; Skyclave Squid; Snapping Gnarlid; Spitfire Lagac; Sporemound; Tatyova, Benthic Druid; Territorial Baloth; Territorial Scythecat; Tireless Provisioner; Tireless Tracker; Tunneling Geopede; Undergrowth Champion; Valakut Exploration; Valakut Predator; Wave-Wing Elemental; Zendikar's Roil.
- **Ruso**. Aesi, Tyrant of Gyre Strait; Architect of the Untamed; Courser of Kruphix; Druid Class; Evolution Sage; Maja, Bretagard Protector; Omnath, Locus of the Roil; Primeval Bounty; Roaring Earth; Stone-Seeder Hierophant; Tatyova, Benthic Druid; Tireless Tracker; Trench Behemoth; Vinelasher Kudzu.

Las tres coincidencias adicionales en alemán son *Commander Sofia Daguerre*, *Crash Landing* y *Legion’s Landing // Adanto, the First Fort*. En japonés la coincidencia adicional es *Legion’s Landing // Adanto, the First Fort*. Las 50 coincidencias adicionales en chino tradicional son admonition angel; adventuring gear; baloth woodcrasher; bloodghast; bristly bill, spine sower; calcite snapper; caustic crawler; cosi's ravager; dúnedain rangers; emeria angel; eternity vessel; fledgling griffin; geyser glider; glyph elemental; grazing gladehart; groundswell; hagra crocodile; hedron crab; hedron rover; hedron scrabbler; mysteries of the deep; nesting dragon; nissa, resurgent animist; ob nixilis, the fallen; obuun, mul daya ancestor; plated geopede; quest for the necropolis; reckless pyrosurfer; rest for the weary; roil cartographer; roil elemental; scrib nibblers; searing blaze; shoal serpent; snapping creeper; soul stair expedition; springheart nantuko; steppe lynx; strider, ranger of the north; sunspring expedition; surrakar marauder; tato farmer; territory culler; the necrobloom; tideforce elemental; tomb hex; trove warden; turntimber basilisk; windrider eel; zektar shrine expedition.
