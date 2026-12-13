## Context

La TUI resuelve hoy `cfg.Theme` a un `colorScheme`, pero `resolveColorScheme` siempre devuelve la paleta `default` y los estilos se construyen dentro de `newModelWithTracker`. El comando `/models` ya aporta el patrón de overlay, navegación, filtrado y selección que debe seguir `/themes`. La configuración se carga desde `config.yaml` con Viper y ya usa `yaml.v3` para archivos auxiliares.

## Goals / Non-Goals

**Goals:**

- Ofrecer `default` y las cuatro variantes oficiales de Tokyo Night como temas integrados.
- Seleccionar y aplicar un tema durante la ejecución mediante `/themes`.
- Descubrir temas YAML en `<config-dir>/themes` sin configuración adicional.
- Mantener una única representación de paleta para temas integrados y personalizados.

**Non-Goals:**

- Descargar temas, observar cambios en disco o recargarlos durante la ejecución.
- Herencia, valores parciales o composición entre temas.
- Persistir automáticamente una selección hecha desde `/themes`; `theme` en `config.yaml` seguirá definiendo el tema de arranque.
- Cambiar tipografías, espaciado, bordes o glifos.

## Decisions

### Representar cada tema con la paleta existente

Se expondrá en configuración una estructura de tema con los mismos diez colores de `colorScheme`: `bg_base`, `bg_raised`, `border`, `text`, `text_muted`, `text_subtle`, `status`, `accent`, `accent_soft`, `success` y `error`. Cada valor deberá ser un color hexadecimal `#RRGGBB`.

Esto evita un segundo modelo de estilos y permite que la misma ruta aplique temas integrados y personalizados. Se descartan temas parciales con fallback porque pueden producir contrastes impredecibles y complican la validación.

### Usar el nombre de archivo como identificador

Cada archivo `.yml` o `.yaml` directamente dentro de `<config-dir>/themes` define un tema; su nombre sin extensión es el identificador mostrado y aceptado por `theme`. Los archivos se leen en orden lexical y un tema personalizado con el mismo identificador que uno integrado será rechazado.

Esto elimina metadatos duplicados y precedencias ambiguas. No se recorrerán subdirectorios.

### Nombrar explícitamente las variantes integradas

El selector mostrará `default`, `tokyonight-night`, `tokyonight-moon`, `tokyonight-storm` y `tokyonight-day`. Los nombres planos encajan con el campo `theme` actual y con los nombres derivados de archivos.

### Reutilizar el comportamiento del selector de modelos

`/themes` abrirá un overlay síncrono con navegación por flechas, filtro por texto, Enter para aplicar y Escape para cancelar. La selección reconstruirá los estilos dependientes del color, actualizará el renderer Markdown y volverá a renderizar el contenido visible.

Se reutiliza el comportamiento, no un componente genérico nuevo: solo hay dos selectores y extraer una abstracción compartida ahora aumentaría el alcance sin necesidad.

### Cargar y validar al iniciar

La carga de configuración descubrirá automáticamente `<directorio de config.yaml>/themes`. Un directorio ausente significa que no hay temas personalizados. Un archivo inválido, un color faltante, un valor no hexadecimal o un identificador duplicado abortará el inicio con un error que incluya la ruta del archivo.

## Risks / Trade-offs

- [Cambiar estilos en caliente puede dejar contenido renderizado con la paleta anterior] → reconstruir el renderer y volver a renderizar todos los bloques antes de refrescar viewports.
- [Los temas claros pueden revelar colores codificados fuera de `colorScheme`] → mover los colores visuales restantes que afecten contraste a la paleta y cubrir Tokyo Night Day en pruebas.
- [Un archivo personalizado roto impide iniciar] → informar archivo y campo exactos; se prefiere fallo explícito a una apariencia parcialmente ilegible.
- [La selección no persiste entre ejecuciones] → documentar que la persistencia se realiza con `theme` en `config.yaml`, igual que la configuración actual.

## Migration Plan

No se requiere migración: `theme: default` y configuraciones sin `theme` conservan la apariencia existente. El rollback consiste en retirar el comando y las paletas nuevas; los archivos del directorio `themes` no modifican otros datos.

## Open Questions

Ninguna.
