## Purpose

Definir los temas disponibles y su selección y aplicación en la TUI.

## Requirements

### Requirement: Temas integrados disponibles
La aplicación SHALL ofrecer los temas integrados `default`, `tokyonight-night`, `tokyonight-moon`, `tokyonight-storm` y `tokyonight-day`, y SHALL conservar la apariencia actual bajo el nombre `default`.

#### Scenario: Inicio con una variante integrada
- **WHEN** la configuración establece `theme: tokyonight-moon`
- **THEN** la TUI inicia usando la paleta Tokyo Night Moon

#### Scenario: Compatibilidad del tema predeterminado
- **WHEN** la configuración omite `theme` o establece `theme: default`
- **THEN** la TUI usa la paleta predeterminada existente

### Requirement: Selector interactivo de temas
La aplicación SHALL reconocer `/themes` como slash command integrado y SHALL abrir un selector con todos los temas integrados y personalizados disponibles.

#### Scenario: Abrir el selector
- **WHEN** el usuario introduce `/themes` y presiona Enter
- **THEN** la aplicación abre un menú de temas equivalente al selector de modelos y no envía el texto al modelo

#### Scenario: Filtrar temas
- **WHEN** el selector está abierto y el usuario introduce texto
- **THEN** el menú muestra únicamente los identificadores de tema que contienen el filtro sin distinguir mayúsculas

#### Scenario: Cancelar la selección
- **WHEN** el usuario presiona Escape en el selector
- **THEN** el menú se cierra sin cambiar el tema activo

### Requirement: Aplicación inmediata del tema
La aplicación SHALL aplicar el tema seleccionado a toda la TUI durante la ejecución actual sin reiniciar ni alterar la conversación.

#### Scenario: Seleccionar un tema
- **WHEN** el usuario resalta un tema disponible y presiona Enter
- **THEN** la aplicación cierra el selector, aplica la paleta a controles y contenido renderizado, y muestra el tema seleccionado en el estado

#### Scenario: Selección sin resultados
- **WHEN** el filtro no produce resultados y el usuario presiona Enter
- **THEN** la aplicación mantiene abierto el selector y conserva el tema activo

### Requirement: Tema inicial válido
La aplicación MUST rechazar un identificador configurado en `theme` que no corresponda a un tema integrado o personalizado cargado.

#### Scenario: Tema configurado inexistente
- **WHEN** `theme` contiene un identificador que no está disponible
- **THEN** el inicio falla con un error que identifica el tema desconocido
