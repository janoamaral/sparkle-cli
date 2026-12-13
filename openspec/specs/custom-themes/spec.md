## Purpose

Definir el descubrimiento, formato y unicidad de los temas personalizados.

## Requirements

### Requirement: Descubrimiento automático de temas personalizados
La aplicación SHALL cargar los archivos `.yml` y `.yaml` ubicados directamente en el directorio `themes` junto al archivo de configuración y SHALL usar el nombre del archivo sin extensión como identificador del tema.

#### Scenario: Directorio ausente
- **WHEN** el directorio `themes` no existe
- **THEN** la aplicación inicia normalmente con los temas integrados

#### Scenario: Cargar un tema YAML
- **WHEN** existe un archivo válido `themes/solarized.yml`
- **THEN** `solarized` queda disponible para el campo `theme` y para el selector `/themes`

#### Scenario: Ignorar entradas no compatibles
- **WHEN** el directorio contiene subdirectorios o archivos cuya extensión no es `.yml` ni `.yaml`
- **THEN** la aplicación ignora esas entradas

### Requirement: Formato de tema personalizado
Cada archivo de tema MUST ser un mapa YAML que defina exactamente una paleta completa mediante `bg_base`, `bg_raised`, `border`, `text`, `text_muted`, `text_subtle`, `status`, `accent`, `accent_soft`, `success` y `error`; cada valor MUST usar el formato hexadecimal `#RRGGBB`.

#### Scenario: Paleta válida
- **WHEN** un archivo define todos los campos requeridos con colores hexadecimales válidos
- **THEN** la aplicación carga el tema con esos colores

#### Scenario: Campo faltante
- **WHEN** un archivo omite uno de los campos requeridos
- **THEN** el inicio falla con un error que incluye la ruta y el campo faltante

#### Scenario: Color inválido
- **WHEN** un campo contiene un valor que no cumple `#RRGGBB`
- **THEN** el inicio falla con un error que incluye la ruta y el campo inválido

### Requirement: Identificadores de tema únicos
Un tema personalizado MUST NOT usar el identificador de otro tema integrado o personalizado, comparado sin distinguir mayúsculas.

#### Scenario: Colisión con tema integrado
- **WHEN** existe `themes/default.yml`
- **THEN** el inicio falla con un error de identificador duplicado que incluye la ruta del archivo

#### Scenario: Colisión entre archivos personalizados
- **WHEN** dos archivos producen el mismo identificador sin distinguir mayúsculas
- **THEN** el inicio falla con un error que identifica ambos archivos en conflicto
