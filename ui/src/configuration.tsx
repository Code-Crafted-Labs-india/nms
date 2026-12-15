import { useCallback, useEffect, useMemo, useState } from 'react'
import type { FormEvent } from 'react'
import { AlertTriangle, FileCode2, Pencil, Plus, RefreshCw, Save, Trash2 } from 'lucide-react'
import {
  ApiError, dashboardApi,
  type ConfigurationDevice, type ConfigurationPlan, type ConfigurationTemplate,
  type ConfigurationTemplatePayload,
} from './api'

const fieldClass = 'mt-1.5 w-full rounded-lg border border-white/10 bg-[#080f0e] px-3 py-2.5 text-sm text-slate-100 outline-none focus-visible:border-emerald-400/50 focus-visible:ring-2 focus-visible:ring-emerald-400/10'
const labelClass = 'block text-xs font-semibold text-slate-400'

type TemplateForm = ConfigurationTemplatePayload

function emptyTemplate(): TemplateForm {
  return {
    name: '', vendor: '', model: '', os_family: '', os_version: '',
    profile: '', description: '', commands: [],
  }
}

function displayTime(value: string) {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

function errorMessage(error: unknown, fallback: string) {
  return error instanceof ApiError || error instanceof Error ? error.message : fallback
}

export function ConfigurationTemplatesPage({ canManage }: { canManage: boolean }) {
  const [templates, setTemplates] = useState<ConfigurationTemplate[]>([])
  const [form, setForm] = useState<TemplateForm>(emptyTemplate)
  const [editingID, setEditingID] = useState<number | null>(null)
  const [commandsText, setCommandsText] = useState('')
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  const refresh = useCallback(async () => {
    try {
      const result = await dashboardApi.configurationTemplates()
      setTemplates(result.templates)
      setError('')
    } catch (requestError) {
      setError(errorMessage(requestError, 'Configuration templates could not be loaded.'))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => { void refresh() }, [refresh])

  function resetForm() {
    setForm(emptyTemplate())
    setCommandsText('')
    setEditingID(null)
    setError('')
    setNotice('')
  }

  function editTemplate(template: ConfigurationTemplate) {
    setEditingID(template.id)
    setForm({
      name: template.name, vendor: template.vendor, model: template.model,
      os_family: template.os_family, os_version: template.os_version,
      profile: template.profile, description: template.description,
      commands: template.commands,
    })
    setCommandsText(template.commands.join('\n'))
    setError('')
    setNotice('')
  }

  async function saveTemplate(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError('')
    setNotice('')
    const payload = {
      ...form,
      name: form.name.trim(),
      vendor: form.vendor.trim(),
      model: form.model.trim(),
      os_family: form.os_family.trim(),
      os_version: form.os_version.trim(),
      profile: form.profile.trim(),
      description: form.description.trim(),
      commands: commandsText.split(/\r?\n/).map(command => command.trim()),
    }
    try {
      const result = editingID === null
        ? await dashboardApi.createConfigurationTemplate(payload)
        : await dashboardApi.updateConfigurationTemplate(editingID, payload)
      const message = `Template “${result.template.name}” ${editingID === null ? 'created' : 'updated'}.`
      resetForm()
      setNotice(message)
      await refresh()
    } catch (requestError) {
      setError(errorMessage(requestError, 'The template could not be saved.'))
    } finally {
      setBusy(false)
    }
  }

  async function removeTemplate(template: ConfigurationTemplate) {
    if (!window.confirm(`Delete “${template.name}”? Existing run plans will remain in the audit history.`)) return
    setBusy(true)
    setError('')
    setNotice('')
    try {
      await dashboardApi.deleteConfigurationTemplate(template.id)
      if (editingID === template.id) resetForm()
      setNotice(`Template “${template.name}” deleted.`)
      await refresh()
    } catch (requestError) {
      setError(errorMessage(requestError, 'The template could not be deleted.'))
    } finally {
      setBusy(false)
    }
  }

  function update<K extends keyof TemplateForm>(key: K, value: TemplateForm[K]) {
    setForm(current => ({ ...current, [key]: value }))
  }

  return <div className="space-y-4">
    <div className="flex items-start gap-3 rounded-xl border border-amber-400/20 bg-amber-400/[.045] p-4">
      <AlertTriangle size={18} className="mt-0.5 shrink-0 text-amber-300"/>
      <div>
        <p className="text-sm font-semibold text-amber-200">Templates store command text; they do not execute it</p>
        <p className="mt-1 text-xs leading-5 text-slate-400">Create a separate template for each vendor, model, and OS/firmware version. Do not include passwords, SNMP communities, private keys, or other secrets in commands.</p>
      </div>
    </div>

    <section className="grid gap-4 xl:grid-cols-[minmax(0,1.05fr)_minmax(320px,.95fr)]">
      <form onSubmit={saveTemplate} className="panel space-y-4 p-5">
        <header className="flex items-start justify-between gap-3">
          <div><p className="label">{editingID === null ? 'Template builder' : `Editing template #${editingID}`}</p><h2 className="mt-1 text-lg font-semibold text-white">{editingID === null ? 'Create a device template' : 'Update template'}</h2></div>
          {editingID !== null && <button type="button" onClick={resetForm} className="rounded-lg border border-white/10 px-3 py-2 text-xs text-slate-400 hover:text-white">New template</button>}
        </header>
        <fieldset disabled={!canManage || busy} className="grid gap-3 sm:grid-cols-2 disabled:opacity-60">
          <label className={labelClass}>Template name<input className={fieldClass} value={form.name} onChange={event=>update('name',event.target.value)} maxLength={80} required placeholder="Access switch baseline"/></label>
          <label className={labelClass}>Vendor<input className={fieldClass} value={form.vendor} onChange={event=>update('vendor',event.target.value)} maxLength={100} required placeholder="Vendor"/></label>
          <label className={labelClass}>Exact model<input className={fieldClass} value={form.model} onChange={event=>update('model',event.target.value)} maxLength={100} required placeholder="Model identifier"/></label>
          <label className={labelClass}>OS family<input className={fieldClass} value={form.os_family} onChange={event=>update('os_family',event.target.value)} maxLength={100} required placeholder="Network OS"/></label>
          <label className={labelClass}>OS / firmware version<input className={fieldClass} value={form.os_version} onChange={event=>update('os_version',event.target.value)} maxLength={100} required placeholder="5.4.2"/></label>
          <label className={labelClass}>Profile key<input className={fieldClass} value={form.profile} onChange={event=>update('profile',event.target.value)} maxLength={120} required placeholder="vendor-model@5.4.2"/></label>
          <label className={`${labelClass} sm:col-span-2`}>Purpose / notes<textarea className={`${fieldClass} min-h-20 resize-y`} value={form.description} onChange={event=>update('description',event.target.value)} maxLength={500} placeholder="What change does this template describe?"/></label>
          <label className={`${labelClass} sm:col-span-2`}>Commands · one command per line<textarea className={`${fieldClass} min-h-48 resize-y font-mono text-xs leading-5`} value={commandsText} onChange={event=>setCommandsText(event.target.value)} required placeholder={'configure terminal\ninterface {{PORT}}\nshow running-config'} spellCheck={false}/><span className="mt-1 block text-[10px] font-normal text-slate-500">Up to 100 lines and 512 characters per line. Use {'{{NAME}}'} for a per-run value. Secret substitution is not supported; never include credentials.</span></label>
        </fieldset>
        {!canManage && <p className="text-xs text-slate-500">Your role can view templates but cannot create or edit them.</p>}
        {error && <p role="alert" className="rounded-lg border border-rose-400/20 bg-rose-400/5 p-3 text-sm text-rose-300">{error}</p>}
        {notice && <p role="status" className="rounded-lg border border-emerald-400/20 bg-emerald-400/5 p-3 text-sm text-emerald-200">{notice}</p>}
        <button disabled={!canManage || busy} className="inline-flex items-center gap-2 rounded-lg bg-[#d6ff8a] px-4 py-2.5 text-sm font-bold text-[#10150b] disabled:opacity-50">
          {busy ? <RefreshCw size={15} className="animate-spin"/> : editingID === null ? <Plus size={15}/> : <Save size={15}/>}
          {editingID === null ? 'Save template' : 'Update template'}
        </button>
      </form>

      <section className="panel min-w-0 overflow-hidden">
        <header className="flex items-center justify-between gap-3 border-b border-white/7 px-5 py-4">
          <div><p className="label">Reusable command library</p><h2 className="mt-1 font-semibold text-white">Device templates <span className="ml-1 text-xs font-normal text-slate-500">{templates.length}</span></h2></div>
          <button type="button" onClick={()=>{setLoading(true);void refresh()}} disabled={loading} aria-label="Refresh templates" className="grid size-9 place-items-center rounded-lg border border-white/10 text-slate-400 hover:text-white disabled:opacity-50"><RefreshCw size={15} className={loading?'animate-spin':''}/></button>
        </header>
        {loading ? <p className="p-6 text-sm text-slate-500">Loading templates…</p>
          : templates.length ? <div className="max-h-[760px] divide-y divide-white/[.06] overflow-y-auto">
            {templates.map(template=><article key={template.id} className="min-w-0 p-4">
              <div className="flex items-start justify-between gap-3">
                <div className="min-w-0"><div className="flex flex-wrap items-center gap-2"><FileCode2 size={15} className="text-emerald-300"/><h3 className="font-medium text-slate-200">{template.name}</h3></div><p className="mt-1 text-xs text-slate-500">{template.vendor} · {template.model}</p><p className="mt-1 text-[11px] text-slate-500">{template.os_family} {template.os_version} · <span className="font-mono">{template.profile}</span></p>{template.description&&<p className="mt-2 text-xs leading-5 text-slate-400">{template.description}</p>}</div>
                <div className="flex shrink-0 gap-1">
                  <button type="button" disabled={!canManage || busy} onClick={()=>editTemplate(template)} aria-label={`Edit ${template.name}`} className="grid size-8 place-items-center rounded-md border border-white/10 text-slate-400 hover:text-white disabled:opacity-40"><Pencil size={14}/></button>
                  <button type="button" disabled={!canManage || busy} onClick={()=>void removeTemplate(template)} aria-label={`Delete ${template.name}`} className="grid size-8 place-items-center rounded-md border border-white/10 text-slate-400 hover:border-rose-400/30 hover:text-rose-300 disabled:opacity-40"><Trash2 size={14}/></button>
                </div>
              </div>
              <pre className="mt-3 max-h-40 overflow-auto rounded-lg border border-white/5 bg-black/25 p-3 text-[11px] leading-5 text-slate-300">{template.commands.join('\n')}</pre>
              <p className="mt-2 text-[10px] text-slate-600">Updated {displayTime(template.updated_at)} · {template.commands.length} command{template.commands.length===1?'':'s'}</p>
            </article>)}
          </div> : <div className="p-8 text-center"><FileCode2 className="mx-auto text-slate-600" size={25}/><p className="mt-3 text-sm text-slate-400">No templates yet</p><p className="mt-1 text-xs text-slate-600">Add a model- and firmware-specific command set to start the library.</p></div>}
      </section>
    </section>
  </div>
}

export function ConfigurationRunPage({ canCreatePlan }: { canCreatePlan: boolean }) {
  const [templates, setTemplates] = useState<ConfigurationTemplate[]>([])
  const [devices, setDevices] = useState<ConfigurationDevice[]>([])
  const [plans, setPlans] = useState<ConfigurationPlan[]>([])
  const [templateID, setTemplateID] = useState('')
  const [deviceID, setDeviceID] = useState('')
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [savedCommands, setSavedCommands] = useState<string[]>([])
  const [variableValues, setVariableValues] = useState<Record<string, string>>({})

  const refresh = useCallback(async () => {
    try {
      const [templateResult, deviceResult, planResult] = await Promise.all([
        dashboardApi.configurationTemplates(),
        dashboardApi.configurationDevices(),
        dashboardApi.configurationPlans(),
      ])
      setTemplates(templateResult.templates)
      setDevices(deviceResult.devices)
      setPlans(planResult.plans)
      setError('')
    } catch (requestError) {
      setError(errorMessage(requestError, 'Run center data could not be loaded.'))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => { void refresh() }, [refresh])
  const selectedTemplate = templates.find(template=>String(template.id)===templateID) ?? templates[0]
  const compatibleDevices = useMemo(() => selectedTemplate
    ? devices.filter(device =>
      device.deviceType.trim().toLowerCase() === selectedTemplate.model.trim().toLowerCase()
      && device.osDetection.version === selectedTemplate.os_version)
    : [], [devices, selectedTemplate])
  const templateVariables = useMemo(() => {
    const names = new Set<string>()
    for (const command of selectedTemplate?.commands ?? []) {
      for (const match of command.matchAll(/\{\{([A-Za-z][A-Za-z0-9_]*)\}\}/g)) names.add(match[1])
    }
    return [...names].sort()
  }, [selectedTemplate])
  const selectedDevice = compatibleDevices.find(device=>String(device.id)===deviceID) ?? compatibleDevices[0]

  async function createPlan(event: FormEvent) {
    event.preventDefault()
    if (!selectedTemplate || !selectedDevice) return
    setBusy(true)
    setError('')
    setNotice('')
    setSavedCommands([])
    try {
      const variables = Object.fromEntries(templateVariables.map(name=>[name, variableValues[name] ?? '']))
      const result = await dashboardApi.createConfigurationTemplatePlan(selectedTemplate.id, selectedDevice.id, variables)
      setSavedCommands(result.commands)
      setNotice(`Run plan ${result.id} saved for ${result.hostname}. ${result.message}`)
      const updated = await dashboardApi.configurationPlans()
      setPlans(updated.plans)
    } catch (requestError) {
      setError(errorMessage(requestError, 'Unable to save the run plan.'))
    } finally {
      setBusy(false)
    }
  }

  return <div className="space-y-4">
    <div className="flex items-start gap-3 rounded-xl border border-amber-400/25 bg-amber-400/[.055] p-4">
      <AlertTriangle size={18} className="mt-0.5 shrink-0 text-amber-300"/>
      <div><p className="text-sm font-semibold text-amber-200">Execution is not connected</p><p className="mt-1 text-xs leading-5 text-slate-400">This page selects a matching device and saves an auditable run plan. Commands are not sent to switches. Live execution needs an approved transport, protected device credentials, a lab-validated vendor adapter, and explicit change controls.</p></div>
    </div>

    <section className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_minmax(320px,.8fr)]">
      <form onSubmit={createPlan} className="panel space-y-5 p-5">
        <header><p className="label">Run center</p><h2 className="mt-1 text-lg font-semibold text-white">Select template and target</h2><p className="mt-1 text-xs text-slate-500">Only exact inventory model and latest SNMP firmware matches are selectable.</p></header>
        <fieldset disabled={!canCreatePlan || busy || loading} className="grid gap-4 sm:grid-cols-2 disabled:opacity-60">
          <label className={labelClass}>Configuration template<select className={fieldClass} value={templateID || selectedTemplate?.id.toString() || ''} onChange={event=>{setTemplateID(event.target.value);setVariableValues({});setNotice('');setError('');setSavedCommands([])}} required><option value="">Select a template</option>{templates.map(template=><option key={template.id} value={template.id}>{template.name} · {template.model} · {template.os_version}</option>)}</select></label>
          <label className={labelClass}>Target switch<select className={fieldClass} value={deviceID || selectedDevice?.id.toString() || ''} onChange={event=>{setDeviceID(event.target.value);setNotice('');setError('');setSavedCommands([])}} required disabled={!compatibleDevices.length}><option value="">Select a matching device</option>{compatibleDevices.map(device=><option key={device.id} value={device.id}>{device.hostname} · {device.ipAddress}</option>)}</select></label>
        </fieldset>
        {selectedTemplate&&<div className="rounded-lg border border-white/8 bg-black/15 p-4">
          <p className="label">Template target</p><p className="mt-2 text-sm font-medium text-slate-200">{selectedTemplate.vendor} · {selectedTemplate.model}</p><p className="mt-1 text-xs text-slate-400">{selectedTemplate.os_family} {selectedTemplate.os_version} · <span className="font-mono">{selectedTemplate.profile}</span></p>
          {selectedDevice ? <p className="mt-3 text-xs text-emerald-300">{selectedDevice.hostname} · {selectedDevice.ipAddress} · identity status: {selectedDevice.osDetection.status}</p>
            : <p className="mt-3 text-xs text-amber-300">No inventory device currently matches this exact model and firmware. Verify the device model and fresh SNMP identity before creating a plan.</p>}
        </div>}
        {templateVariables.length>0&&<fieldset disabled={!canCreatePlan || busy || loading} className="grid gap-3 sm:grid-cols-2 disabled:opacity-60"><legend className="label mb-2">Template values</legend>{templateVariables.map(name=><label key={name} className={labelClass}>{name}<input className={fieldClass} value={variableValues[name]??''} onChange={event=>setVariableValues(current=>({...current,[name]:event.target.value}))} maxLength={128} required placeholder={`Value for ${name}`}/></label>)}</fieldset>}
        {selectedTemplate&&<div><p className="label">Command preview · {selectedTemplate.commands.length} line{selectedTemplate.commands.length===1?'':'s'}</p><pre className="mt-2 max-h-80 overflow-auto rounded-lg border border-white/8 bg-black/30 p-4 text-xs leading-6 text-emerald-200">{selectedTemplate.commands.join('\n')}</pre></div>}
        {!canCreatePlan&&<p className="text-xs text-slate-500">Your role can review templates but cannot create run plans.</p>}
        {error&&<p role="alert" className="rounded-lg border border-rose-400/20 bg-rose-400/5 p-3 text-sm text-rose-300">{error}</p>}
        {notice&&<p role="status" className="rounded-lg border border-emerald-400/20 bg-emerald-400/5 p-3 text-sm text-emerald-200">{notice}</p>}
        {savedCommands.length>0&&<div><p className="label">Saved plan commands · not applied</p><pre className="mt-2 max-h-56 overflow-auto rounded-lg border border-white/8 bg-black/30 p-4 text-xs leading-6 text-slate-300">{savedCommands.join('\n')}</pre></div>}
        <button disabled={!canCreatePlan || busy || loading || !selectedTemplate || !selectedDevice || templateVariables.some(name=>!variableValues[name]?.trim())} className="inline-flex items-center gap-2 rounded-lg bg-[#d6ff8a] px-4 py-2.5 text-sm font-bold text-[#10150b] disabled:opacity-50">
          {busy?<RefreshCw size={15} className="animate-spin"/>:<Save size={15}/>} Create run plan · not sent
        </button>
        {!loading&&!templates.length&&<p className="text-xs text-slate-500">Create a device template before using the run center.</p>}
      </form>

      <section className="panel min-w-0 overflow-hidden">
        <header className="flex items-center justify-between gap-3 border-b border-white/7 px-5 py-4"><div><p className="label">Configuration history</p><h2 className="mt-1 font-semibold text-white">Saved plans <span className="ml-1 text-xs font-normal text-slate-500">{plans.length}</span></h2></div><button type="button" onClick={()=>{setLoading(true);void refresh()}} disabled={loading} aria-label="Refresh run plans" className="grid size-9 place-items-center rounded-lg border border-white/10 text-slate-400 hover:text-white disabled:opacity-50"><RefreshCw size={15} className={loading?'animate-spin':''}/></button></header>
        {loading ? <p className="p-6 text-sm text-slate-500">Loading run center…</p>
          : plans.length ? <div className="max-h-[740px] divide-y divide-white/[.06] overflow-y-auto">
            {plans.map(plan=><article key={plan.id} className="p-4">
              <div className="flex flex-wrap items-center gap-2"><strong className="text-sm text-slate-200">{plan.hostname}</strong><span className="rounded-full border border-amber-400/20 bg-amber-400/5 px-2 py-0.5 text-[10px] text-amber-200">DRAFT · NOT APPLIED</span></div>
              <p className="mt-1 text-xs text-slate-500">{plan.operation==='template_run'?'Template run plan':plan.operation==='create_vlan'?'Create VLAN':plan.operation==='configure_port'?'Configure port':'Configuration plan'} · {plan.profile} · {displayTime(plan.created_at)}</p>
              <pre className="mt-3 max-h-44 overflow-auto rounded-lg bg-black/25 p-3 text-[11px] leading-5 text-slate-300">{plan.commands.join('\n')}</pre>
              <p className="mt-2 text-[10px] text-slate-600">Plan #{plan.id} · by {plan.created_by}</p>
            </article>)}
          </div> : <div className="p-8 text-center"><p className="text-sm text-slate-400">No plans have been generated</p><p className="mt-1 text-xs text-slate-600">Saved run plans appear here for review.</p></div>}
      </section>
    </section>
  </div>
}
