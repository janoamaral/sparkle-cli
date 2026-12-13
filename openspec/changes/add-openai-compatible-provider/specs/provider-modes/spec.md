# Spec Delta

## Purpose

Permite administrar varios proveedores y sus modelos desde una configuración
común, seleccionando el protocolo y enrutando cada solicitud al backend
correspondiente.

## ADDED Requirements

### Requirement: Configurar un catálogo de proveedores

La aplicación SHALL aceptar un mapa `providers` cuyos identificadores sean los
nombres de proveedor y cuyos valores contengan `base`, `mode`, `models` y
opciones específicas como `api_key`.

#### Scenario: Ollama y Strata configurados

- **WHEN** `providers` contiene entradas `ollama` y `strata`
- **THEN** cada entrada conserva su propia base, modo, credencial y catálogo de modelos

#### Scenario: Configuración sin providers

- **WHEN** una configuración existente no contiene `providers`
- **THEN** la aplicación crea un proveedor Ollama compatible a partir de `ollama_url`, `api_key` y `model`

### Requirement: Validar el modo del proveedor

Cada proveedor SHALL declarar `mode` como `ollama` o `openai`, usando `ollama`
cuando el modo de una entrada compatible esté ausente.

#### Scenario: Modo OpenAI

- **WHEN** un proveedor tiene `mode: openai`
- **THEN** sus solicitudes usan el protocolo OpenAI compatible

#### Scenario: Modo inválido

- **WHEN** un proveedor contiene un modo distinto de `ollama` u `openai`
- **THEN** la carga de configuración falla e identifica el proveedor y los modos válidos

### Requirement: Enrutar modelos a proveedores

La aplicación SHALL identificar el modelo activo con `provider/model` y SHALL
mantener el proveedor junto al nombre del modelo durante la selección y la
ejecución de solicitudes.

#### Scenario: Modelo calificado

- **WHEN** la configuración establece `model: strata/gpt-4o-mini`
- **THEN** las solicitudes usan la base, modo y credencial del proveedor `strata` con el modelo `gpt-4o-mini`

#### Scenario: Modelo heredado sin proveedor

- **WHEN** la configuración existente establece `model: gemma4b` sin `providers`
- **THEN** la aplicación lo resuelve contra el proveedor Ollama compatible

### Requirement: Mostrar proveedor y modelo

La selección de modelos SHALL mostrar el nombre legible del proveedor y el
nombre del modelo en cada opción, con el proveedor visualmente secundario.

#### Scenario: Selector con modelos de varios proveedores

- **WHEN** el catálogo contiene `ollama/gemma4b` y `strata/gpt-4o-mini`
- **THEN** el selector muestra `Ollama` en estilo gris junto a `gemma4b` y `Strata` en estilo gris junto a `gpt-4o-mini`

#### Scenario: Filtrar modelos

- **WHEN** el usuario filtra por proveedor o por nombre de modelo
- **THEN** el selector conserva y muestra las opciones coincidentes sin perder su proveedor

### Requirement: Usar protocolos por proveedor

En modo `openai`, la aplicación SHALL enviar chat a `/chat/completions`,
embeddings a `/embeddings` y listado de modelos a `/models` relativos a `base`;
en modo `ollama` SHALL conservar sus rutas actuales.

#### Scenario: Chat OpenAI con streaming

- **WHEN** se solicita una respuesta para un modelo de un proveedor OpenAI
- **THEN** se envía un payload Chat Completions y se procesan eventos SSE hasta `[DONE]`

#### Scenario: Embeddings OpenAI

- **WHEN** se solicitan embeddings a un proveedor OpenAI
- **THEN** se envían `input` y `model`, y `data[].embedding` se convierte al formato interno

### Requirement: Aplicar credenciales específicas

La aplicación SHALL usar la `api_key` del proveedor seleccionado como
`Authorization: Bearer <api_key>` y SHALL omitir la cabecera cuando esté vacía.

#### Scenario: Dos proveedores con claves distintas

- **WHEN** se alterna entre dos proveedores con diferentes `api_key`
- **THEN** cada solicitud usa únicamente la credencial del proveedor seleccionado

#### Scenario: Proveedor sin clave

- **WHEN** el proveedor seleccionado no tiene `api_key`
- **THEN** la solicitud no incluye una credencial vacía o heredada de otro proveedor
