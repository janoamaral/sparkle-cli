# Design

## Context

La configuración se deserializa en `internal/config.Config`, se expande con
`os.ExpandEnv` y se valida antes de construir la aplicación. El cliente
`internal/ollama.Client` concentra las solicitudes HTTP de chat, precarga,
embeddings y listado de modelos, pero actualmente solo recibe URL y modelo.
La clave debe aplicarse de forma uniforme a esos caminos y no filtrarse por los
errores que incluyen cuerpos de respuesta.

## Goals / Non-Goals

**Goals:**

- Exponer `api_key` en la configuración y resolver referencias de entorno.
- Pasar la credencial al cliente HTTP al construirlo.
- Centralizar la aplicación de la cabecera de autenticación para todas las
  solicitudes del cliente.
- Añadir pruebas de carga de configuración, cabecera y ausencia de filtración
  de la clave.
- Actualizar ejemplos y documentación.

**Non-Goals:**

- No introducir un gestor externo de secretos.
- No cambiar el esquema de autenticación del servidor ni añadir renovación,
  expiración o múltiples credenciales.
- No enviar la clave a servicios distintos del servidor configurado.

## Decisions

1. **Campo plano `api_key` en `Config`.** Se seguirá el patrón de
   `qdrant_api_key`, incluyendo `mapstructure:"api_key"` y expansión de
   variables de entorno. Un campo plano evita introducir una jerarquía nueva
   para una única credencial.

2. **Credencial opcional en `ollama.NewClient`.** El constructor recibirá la
   clave además de URL y modelo, y la conservará únicamente en memoria. La
   alternativa de leer configuración desde el paquete HTTP acoplaría el
   transporte al formato de configuración.

3. **Cabecera `Authorization: Bearer <api_key>`.** Un helper interno de
   creación o preparación de solicitudes añadirá esta cabecera solo cuando la
   clave, después de recortar espacios, no esté vacía. Centralizarlo evita que
   chat, preload, embeddings y tags diverjan. No se enviará una cabecera vacía.

4. **Errores sanitizados.** Antes de devolver mensajes derivados del cuerpo de
   una respuesta, se reemplazará cualquier aparición de la clave por un
   marcador. Esto conserva información útil del servidor sin permitir que una
   respuesta o diagnóstico revele el secreto.

5. **Compatibilidad de configuración.** La ausencia de `api_key` conservará
   el flujo actual. Los cambios se cubrirán con un servidor HTTP de prueba que
   verifique la cabecera en cada endpoint relevante y con pruebas de
   configuración que verifiquen valores directos e interpolados.

## Risks / Trade-offs

- [El servidor podría usar una cabecera distinta] → Confirmar el contrato del
  servidor durante la implementación y mantener la cabecera encapsulada en un
  único helper para facilitar un ajuste posterior.
- [Una clave en una URL o payload de error podría filtrarse] → No incorporarla
  a URLs ni cuerpos, sanitizar mensajes de respuesta y evitar imprimir el
  objeto de configuración.
- [Cambiar la firma de `NewClient` rompe consumidores internos o pruebas]
  → Actualizar todos los call sites y usar pruebas compiladas como verificación
  de migración.

## Migration Plan

Agregar el campo con valor vacío por defecto, actualizar la construcción del
cliente y publicar la documentación. Las instalaciones existentes seguirán
funcionando sin cambios; para activar autenticación, el usuario añadirá
`api_key: ${SPARKLE_API_KEY}` o un valor equivalente. El rollback consiste en
retirar el campo y la cabecera, sin migración de datos.
