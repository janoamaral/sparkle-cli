# Spec Delta

## Purpose

Permite que el cliente se autentique de forma segura contra servidores que
requieren una clave API, manteniendo la credencial configurable y fuera de la
salida visible de la aplicación.

## ADDED Requirements

### Requirement: Configurar la clave API

La aplicación SHALL aceptar una opción de configuración `api_key` como cadena y SHALL aplicar la interpolación de variables de entorno disponible para las demás opciones de configuración.

#### Scenario: Clave definida directamente

- **WHEN** el archivo de configuración contiene `api_key` con un valor no vacío
- **THEN** la aplicación carga ese valor como credencial del servidor

#### Scenario: Clave definida mediante entorno

- **WHEN** `api_key` contiene una referencia a una variable de entorno existente
- **THEN** la aplicación resuelve la referencia y usa el valor resultante como credencial

### Requirement: Autenticar solicitudes al servidor

La aplicación SHALL incluir la clave API configurada en el mecanismo de autenticación esperado por el servidor en cada solicitud autenticada.

#### Scenario: Solicitud con clave configurada

- **WHEN** la aplicación realiza una solicitud al servidor y `api_key` tiene un valor
- **THEN** la solicitud incluye la clave API en la cabecera de autenticación acordada con el servidor

#### Scenario: Solicitud sin clave configurada

- **WHEN** la aplicación realiza una solicitud y `api_key` está ausente o vacío
- **THEN** la solicitud conserva el comportamiento actual sin enviar una credencial inventada

### Requirement: Proteger la clave API

La aplicación MUST NOT escribir el valor de `api_key` en logs, mensajes de error, diagnósticos ni contenido mostrado por la interfaz.

#### Scenario: Error de solicitud autenticada

- **WHEN** una solicitud con `api_key` falla o el servidor rechaza la autenticación
- **THEN** el error informa del fallo sin incluir el valor de la clave
