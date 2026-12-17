import { useState } from 'react'
import type { FormEvent } from 'react'
import { CheckCircle, RefreshCw, X } from 'lucide-react'
import type { DeviceModel, DevicePayload, InventoryDevice } from '../../api'

type DeviceDraft = {
  hostname: string; ipAddress: string; deviceType: string; location: string
  assetTag: string; serialNumber: string; cpuModel: string
  firmwareVersion: string; memoryTotalKb: string
  snmpVersion: string; snmpCommunity: string; isMonitored: boolean
}

export function DeviceEditor({ device, models, onClose, onSave }: {
  device: InventoryDevice|null; models: DeviceModel[]; onClose: () => void
  onSave: (payload: DevicePayload) => Promise<void>
}) {
  const [draft, setDraft] = useState<DeviceDraft>({
    hostname: device?.hostname ?? '', ipAddress: device?.ipAddress ?? '',
    deviceType: device?.deviceType ?? models[0]?.modelName ?? '', location: device?.location ?? '',
    assetTag: device?.assetTag ?? '', serialNumber: device?.serialNumber ?? '',
    cpuModel: device?.cpuModel ?? '', firmwareVersion: device?.firmwareVersion ?? '',
    memoryTotalKb: device?.memoryTotalKb?.toString() ?? '',
    snmpVersion: device?.snmpVersion ?? 'v2c', snmpCommunity: '', isMonitored: device?.isMonitored ?? true,
  })
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const update = <K extends keyof DeviceDraft>(key: K, value: DeviceDraft[K]) => setDraft(current => ({ ...current, [key]: value }))
  async function submit(event: FormEvent) {
    event.preventDefault(); setBusy(true); setError('')
    try {
      await onSave({ hostname:draft.hostname.trim(), ip_address:draft.ipAddress.trim(), device_type:draft.deviceType,
        location:draft.location.trim(), snmp_community:draft.snmpCommunity, snmp_version:draft.snmpVersion,
        asset_tag:draft.assetTag.trim(), serial_number:draft.serialNumber.trim(), cpu_model:draft.cpuModel.trim(),
        firmware_version:draft.firmwareVersion.trim(),
        memory_total_kb:draft.memoryTotalKb.trim()?Number(draft.memoryTotalKb):null,
        is_monitored:draft.isMonitored })
    } catch (err) { setError(err instanceof Error ? err.message : 'Unable to save this device.') }
    finally { setBusy(false) }
  }
  const field = 'mt-1.5 w-full rounded-lg border border-white/10 bg-[#080f0e] px-3 py-2.5 text-sm text-slate-100 outline-none transition placeholder:text-slate-600 focus:border-[#d6ff8a]/60 focus:ring-2 focus:ring-[#d6ff8a]/10'
  const label = 'block text-xs font-semibold text-slate-400'
  return <div className="fixed inset-0 z-[60] grid place-items-center overflow-y-auto bg-black/70 p-4 backdrop-blur-sm" onMouseDown={event=>{if(event.target===event.currentTarget)onClose()}}>
    <section role="dialog" aria-modal="true" aria-labelledby="device-form-title" className="my-auto w-full max-w-2xl overflow-hidden rounded-2xl border border-white/10 bg-[#0c1210] shadow-2xl shadow-black/60">
      <header className="flex items-center justify-between border-b border-white/8 px-6 py-5"><div className="flex items-center gap-3"><img src="/ccl-logo-dark.png" alt="" className="size-10 rounded-full object-cover"/><div><p className="text-[10px] font-bold uppercase tracking-[.2em] text-[#d6ff8a]">Code Crafted Labs · NMS</p><h2 id="device-form-title" className="mt-1 text-lg font-semibold text-white">{device ? 'Edit device' : 'Add a device'}</h2></div></div><button type="button" onClick={onClose} aria-label="Close" className="grid size-9 place-items-center rounded-lg border border-white/10 text-slate-500 hover:text-white"><X size={17}/></button></header>
      <form onSubmit={submit} className="space-y-6 p-6">
        <div><p className="label">Device identity</p><div className="mt-3 grid gap-4 sm:grid-cols-2">
          <label className={label}>Hostname <span className="text-[#d6ff8a]">*</span><input className={field} value={draft.hostname} onChange={e=>update('hostname',e.target.value)} required maxLength={255} placeholder="edge-router-01" autoFocus /></label>
          <label className={label}>Management IP <span className="text-[#d6ff8a]">*</span><input className={field} type="text" inputMode="decimal" value={draft.ipAddress} onChange={e=>update('ipAddress',e.target.value)} required placeholder="192.168.10.10" pattern="[0-9a-fA-F:.]+(/[0-9]{1,3})?" title="Enter an IPv4 or IPv6 address, optionally with a CIDR prefix" /></label>
          <label className={label}>Hardware model <span className="text-[#d6ff8a]">*</span><select className={field} value={draft.deviceType} onChange={e=>update('deviceType',e.target.value)} required><option value="" disabled>Select supported model</option>{device&&!models.some(model=>model.modelName===device.deviceType)&&<option value={device.deviceType}>{device.deviceType} · current</option>}{models.map(model=><option key={model.modelName} value={model.modelName}>{model.modelName}</option>)}</select>{!models.length&&<span className="mt-1 block text-[11px] text-amber-300">Hardware catalog unavailable</span>}</label>
          <label className={label}>Site / location<input className={field} value={draft.location} onChange={e=>update('location',e.target.value)} maxLength={255} placeholder="Data center · Rack 04" /></label>
          <label className={label}>Asset tag<input className={field} value={draft.assetTag} onChange={e=>update('assetTag',e.target.value)} maxLength={255} placeholder="PRL-ASSET-001" /></label>
          <label className={label}>Serial number<input className={field} value={draft.serialNumber} onChange={e=>update('serialNumber',e.target.value)} maxLength={255} placeholder="Manufacturer serial" /></label>
          <label className={label}>CPU / processor model<input className={field} value={draft.cpuModel} onChange={e=>update('cpuModel',e.target.value)} maxLength={255} placeholder="Vendor or processor model" /></label>
          <label className={label}>Firmware version<input className={field} value={draft.firmwareVersion} onChange={e=>update('firmwareVersion',e.target.value)} maxLength={255} placeholder="Observed or approved version" /></label>
          <label className={label}>Memory total (KB)<input className={field} type="number" min="0" value={draft.memoryTotalKb} onChange={e=>update('memoryTotalKb',e.target.value)} placeholder="e.g. 8388608" /></label>
        </div></div>
        <div className="border-t border-white/8 pt-5"><p className="label">Monitoring and access</p><div className="mt-3 grid gap-4 sm:grid-cols-2">
          <label className={label}>SNMP version<select className={field} value={draft.snmpVersion} onChange={e=>update('snmpVersion',e.target.value)}><option value="v2c">SNMPv2c · migration / lab</option>{device?.snmpVersion==='v3'&&<option value="v3">SNMPv3 · current</option>}</select>{!device&&<span className="mt-1 block text-[11px] text-slate-600">SNMPv3 onboarding is available when credential profiles are added.</span>}</label>
          {(draft.snmpVersion==='v2c'||draft.snmpVersion==='v1')&&<label className={label}>SNMP community{device&&<span className="ml-1 font-normal text-slate-600">(leave blank to keep current)</span>}<input className={field} type="password" autoComplete="new-password" value={draft.snmpCommunity} onChange={e=>update('snmpCommunity',e.target.value)} placeholder={device?'Stored value is hidden':'Enter the device read-only community'} required={!device} /></label>}
        </div>
        <label className="mt-4 flex cursor-pointer items-start gap-3 rounded-xl border border-white/8 bg-white/[.02] p-4"><input type="checkbox" checked={draft.isMonitored} onChange={e=>update('isMonitored',e.target.checked)} className="mt-0.5 accent-[#d6ff8a]"/><span><strong className="block text-sm font-medium text-slate-200">Monitor this device</strong><span className="mt-1 block text-xs text-slate-500">Include this device in reachability monitoring and fleet health.</span></span></label>
        </div>
        {error&&<p role="alert" className="rounded-lg border border-rose-400/20 bg-rose-400/8 px-3 py-2 text-sm text-rose-300">{error}</p>}
        <footer className="flex flex-col-reverse gap-2 border-t border-white/8 pt-4 sm:flex-row sm:justify-end"><button type="button" onClick={onClose} className="rounded-lg border border-white/10 px-4 py-2.5 text-sm text-slate-400 hover:text-white">Cancel</button><button disabled={busy||!models.length} className="inline-flex items-center justify-center gap-2 rounded-lg bg-[#d6ff8a] px-4 py-2.5 text-sm font-bold text-[#10150b] transition hover:bg-[#e2ffad] disabled:opacity-50">{busy?<RefreshCw size={15} className="animate-spin"/>:<CheckCircle size={15}/>} {device?'Save changes':'Add device'}</button></footer>
      </form>
    </section>
  </div>
}
