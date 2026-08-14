## Why

La interfaz solo dispone de un tema fijo y cambiar su apariencia requiere modificar el código. Un selector interactivo y temas configurables permiten adaptar la TUI sin reiniciarla ni mantener forks locales.

## What Changes

- Agregar el slash command `/themes` con un menú de selección equivalente al selector de modelos.
- Mantener `default` como tema integrado actual.
- Agregar Tokyo Night con las variantes `night`, `moon`, `storm` y `day`.
- Aplicar el tema seleccionado inmediatamente a toda la interfaz.
- Cargar temas personalizados desde archivos `.yml` o `.yaml` del directorio `themes` ubicado junto al archivo de configuración.
- Validar los temas personalizados al iniciar y mostrar errores de configuración accionables.

## Capabilities

### New Capabilities
- `theme-selection`: Selección interactiva y aplicación en caliente de temas integrados o personalizados.
- `custom-themes`: Descubrimiento, formato YAML y validación de temas definidos por el usuario.

### Modified Capabilities

Ninguna.

## Impact

- Configuración y carga de archivos en `internal/config`.
- Estado, estilos, comandos y overlays de la TUI en `internal/tui`.
- Registro y ayuda de slash commands, localización y documentación de configuración.
- No se requieren dependencias nuevas; se reutilizan Bubble Tea, Lip Gloss y el parser YAML existente.
