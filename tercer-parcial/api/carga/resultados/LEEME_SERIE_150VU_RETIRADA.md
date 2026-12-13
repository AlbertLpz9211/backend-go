# Aviso: los crudos de la serie de 150 VU del 12-dic NO se usan

Los archivos `antes150_*.json/.txt` y `despues150_*.json/.txt` de la **primera tanda**
pertenecen a la serie que **se retiro** de `VERIFICACION_S23.md`. Decia que los indices de
trigramas bajaban el p95 de 464 a 14.5 ms (-97 %) a 150 usuarios virtuales. **No es
reproducible**: cuatro corridas posteriores con la maquina en reposo dan p95 de 107 a 98 ms
(-8 %). La causa de la diferencia se investigo y no se encontro (se refuto la hipotesis de la
hinchazon de la tabla).

**No cites esas cifras.** Las buenas son las de la remedida, cuyos crudos son:

| Serie | Archivos |
| --- | --- |
| 150 VU, maquina en reposo, 3 pares intercalados | `remedida_12dic_150vu.log` (las 3 lineas de cada lado) y `q150_sin_indices_1.json` / `q150_con_indices_1.json` (solo la ultima de cada triple) |
| 150 VU, corrida suelta previa | `antes150_maquina_en_reposo_1.json` y `despues150_maquina_en_reposo_1.json` |
| 400 VU, reconfirmacion, 3 pares intercalados | `remedida_12dic_400vu.log` y `q400_sin_indices_1.json` / `q400_con_indices_1.json` |
| Prueba de la hinchazon (sin indices) | `q150_hinchada_1.json` (tabla hinchada) y `q150_aspirada_1.json` (tras VACUUM) |

Se conservan en lugar de borrarlos porque la serie retirada **es material de clase**: la
sesion 23 la usa para ensenar como se destapa una medicion que no se reproduce.
