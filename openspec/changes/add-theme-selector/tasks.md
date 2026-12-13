## 1. Temas y configuración

- [x] 1.1 Definir la paleta compartida e incorporar `default` y las variantes `tokyonight-night`, `tokyonight-moon`, `tokyonight-storm` y `tokyonight-day`.
- [x] 1.2 Cargar archivos `.yml` y `.yaml` desde el directorio `themes` junto a `config.yaml`, usando el nombre del archivo como identificador.
- [x] 1.3 Validar paletas completas, colores `#RRGGBB`, identificadores únicos y el valor inicial de `theme`, con errores que indiquen archivo y campo.
- [x] 1.4 Agregar pruebas de configuración para directorio ausente, carga válida, entradas ignoradas, campos o colores inválidos y colisiones.

## 2. Selector y aplicación en caliente

- [x] 2.1 Registrar `/themes` como comando integrado con textos de ayuda y estado localizados.
- [x] 2.2 Implementar el overlay de temas con listado, filtro, navegación, selección y cancelación siguiendo el comportamiento de `/models`.
- [x] 2.3 Centralizar la construcción de estilos para aplicar la paleta seleccionada, reconstruir el renderer Markdown y volver a renderizar los bloques existentes.
- [x] 2.4 Agregar pruebas TUI que cubran apertura, filtrado, cancelación, selección, ausencia de resultados y conservación de la conversación.

## 3. Documentación y verificación

- [x] 3.1 Documentar los identificadores integrados, `theme` como selección persistente y el formato de un archivo personalizado en `themes`.
- [x] 3.2 Ejecutar el formateador, las pruebas de Go y `openspec validate --change add-theme-selector`.
