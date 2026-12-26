#!/usr/bin/env node
// Generate tipe TypeScript dari JSON Schema kontrak AI (internal/ai/schemas).
//
// Pemakaian (dari folder frontend atau root):
//   node scripts/gen-contracts.mjs            # tulis frontend/src/generated/contracts/*.ts
//   node scripts/gen-contracts.mjs --check    # verifikasi hasil di disk sinkron (exit 1 bila beda)
//
// Output deterministik: tanpa timestamp, urutan schema alfabetis.

import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'
import fs from 'node:fs/promises'
import path from 'node:path'

const scriptDir = path.dirname(fileURLToPath(import.meta.url))
const root = path.resolve(scriptDir, '..')
const frontendDir = path.join(root, 'frontend')
const schemasDir = path.join(root, 'internal', 'ai', 'schemas')
const outDir = path.join(frontendDir, 'src', 'generated', 'contracts')

const require = createRequire(path.join(frontendDir, 'package.json'))
const { compile } = require('json-schema-to-typescript')

const TYPE_NAMES = {
  agent_plan: 'AgentPlan',
  architecture_db_diagram_doc: 'ArchitectureDBDiagramDoc',
  architecture_db_diagram_revision: 'ArchitectureDBDiagramRevision',
  architecture_decisions_doc: 'ArchitectureDecisionsDoc',
  architecture_decisions_revision: 'ArchitectureDecisionsRevision',
  architecture_discussion_sync: 'ArchitectureDiscussionSync',
  architecture_structure_doc: 'ArchitectureStructureDoc',
  architecture_structure_revision: 'ArchitectureStructureRevision',
  binding_draft: 'BindingDraft',
  context: 'ContextContract',
  convert_arch_db: 'ConvertArchDb',
  convert_arch_decisions: 'ConvertArchDecisions',
  convert_arch_structure: 'ConvertArchStructure',
  convert_backend: 'ConvertBackend',
  convert_design: 'ConvertDesign',
  convert_idea: 'ConvertIdea',
  convert_uiux: 'ConvertUiux',
  decision_extraction: 'DecisionExtraction',
  design_tokens_patch: 'DesignTokensPatch',
  error_fix: 'ErrorFix',
  requirement_draft: 'RequirementDraft',
  ui_page_generation: 'UiPageGeneration',
  ux_suggestion: 'UxSuggestion',
}

const BANNER = `/* eslint-disable */
/**
 * AUTO-GENERATED dari internal/ai/schemas/*.schema.json oleh scripts/gen-contracts.mjs.
 * Jangan edit manual. Jalankan: cd frontend && npm run gen:contracts
 */`

function normalize(text) {
  return `${text.replace(/\r\n/g, '\n').trimEnd()}\n`
}

async function buildContracts() {
  const entries = (await fs.readdir(schemasDir))
    .filter((name) => name.endsWith('.schema.json'))
    .sort()
  const outputs = new Map()
  for (const file of entries) {
    const base = file.slice(0, -'.schema.json'.length)
    const typeName = TYPE_NAMES[base] ?? base.replace(/(^|_)([a-z])/g, (_, __, c) => c.toUpperCase())
    const schema = JSON.parse(await fs.readFile(path.join(schemasDir, file), 'utf8'))
    schema.title = typeName
    const ts = await compile(schema, typeName, {
      bannerComment: BANNER,
      additionalProperties: false,
      unreachableDefinitions: true,
      style: { printWidth: 100 },
    })
    outputs.set(`${base}.ts`, normalize(ts))
  }
  return outputs
}

async function main() {
  const checkOnly = process.argv.includes('--check')
  const outputs = await buildContracts()
  if (checkOnly) {
    let stale = false
    for (const [name, content] of outputs) {
      let existing = null
      try {
        existing = await fs.readFile(path.join(outDir, name), 'utf8')
      } catch {
        existing = null
      }
      if (existing !== content) {
        stale = true
        console.error(`OUTDATED: frontend/src/generated/contracts/${name}`)
      }
    }
    let existingNames = []
    try {
      existingNames = (await fs.readdir(outDir)).filter((n) => n.endsWith('.ts'))
    } catch {
      existingNames = []
    }
    for (const name of existingNames) {
      if (!outputs.has(name)) {
        stale = true
        console.error(`STALE: frontend/src/generated/contracts/${name}`)
      }
    }
    if (stale) {
      console.error('Kontrak TS tidak sinkron. Jalankan: cd frontend && npm run gen:contracts')
      process.exit(1)
    }
    console.log(`Kontrak TS sinkron (${outputs.size} file).`)
    return
  }

  await fs.mkdir(outDir, { recursive: true })
  for (const [name, content] of outputs) {
    await fs.writeFile(path.join(outDir, name), content, 'utf8')
  }
  let existingNames = []
  try {
    existingNames = (await fs.readdir(outDir)).filter((n) => n.endsWith('.ts'))
  } catch {
    existingNames = []
  }
  for (const name of existingNames) {
    if (!outputs.has(name)) {
      await fs.rm(path.join(outDir, name))
    }
  }
  console.log(`Ditulis ${outputs.size} file ke frontend/src/generated/contracts/.`)
}

main().catch((err) => {
  console.error(err)
  process.exit(1)
})
