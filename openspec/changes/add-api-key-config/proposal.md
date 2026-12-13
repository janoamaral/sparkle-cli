# Proposal

## Why

El cliente necesita una forma explícita de autenticarse contra el servidor al realizar solicitudes. Una configuración `api_key` permite activar esa autenticación sin hardcodear credenciales y mantiene la clave configurable por archivo o mediante interpolación de variables de entorno.

## What Changes

- Agregar la opción de configuración `api_key`.
- Cargar y validar `api_key` junto con el resto de la configuración.
- Usar la clave configurada para autenticar las solicitudes dirigidas al servidor.
- Documentar la opción, su uso mediante variable de entorno y las consideraciones de manejo de secretos.
- Mantener el comportamiento actual cuando `api_key` no esté configurada, salvo que el servidor requiera autenticación.

## Capabilities

### New Capabilities

- `server-auth`: Configuración y aplicación de una clave API para autenticar las solicitudes del cliente contra el servidor.

### Modified Capabilities

<!-- No existing capability requirements change. -->

## Impact

- `internal/config` y sus pruebas para el nuevo campo de configuración.
- Cliente o capa de transporte que construye las solicitudes al servidor, incluyendo sus pruebas.
- Archivos de configuración de ejemplo y documentación de usuario.
- No se requieren nuevas dependencias; la clave debe permanecer fuera de logs y mensajes de error.
