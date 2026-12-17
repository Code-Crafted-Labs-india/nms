import { useCallback, useEffect, useState } from 'react'
import { AlertTriangle, ChevronLeft, ChevronRight, Filter, Pencil, Plus, RefreshCw, Search, Trash2 } from 'lucide-react'
import { dashboardApi, type DeviceModel, type DevicePayload, type InventoryDevice } from '../../api'
import { formatTime } from '../../utils/format'
import { DeviceDetailPanel } from './DeviceDetailPanel'
import { DeviceEditor } from './DeviceEditor'

export function InventoryView({ permissions }: { permissions:string[] }) {
  const [devices, setDevices] = useState<InventoryDevice[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [totalPages, setTotalPages] = useState(1)
  const [loading, setLoading] = useState(false)
  const [search, setSearch] = useState('')
  const [statusFilter, setStatusFilter] = useState('')
  const [typeFilter, setTypeFilter] = useState('')
  const [selectedId, setSelectedId] = useState<number|null>(null)
  const [models, setModels] = useState<DeviceModel[]>([])
  const [editorDevice, setEditorDevice] = useState<InventoryDevice|null|undefined>(undefined)
  const [deleteTarget, setDeleteTarget] = useState<InventoryDevice|null>(null)
  const [actionError, setActionError] = useState('')
  const [saving, setSaving] = useState(false)
  const [reloadKey, setReloadKey] = useState(0)
  const canCreate = permissions.includes('devices.create')
  const canUpdate = permissions.includes('devices.update')
  const canDelete = permissions.includes('devices.delete')
  const canResolveAlarms = permissions.includes('alarms.resolve')
  const canManageDevices = canCreate || canUpdate || canDelete

  useEffect(() => {
    if (canCreate || canUpdate) dashboardApi.deviceModels().then(setModels).catch(() => setModels([]))
  }, [canCreate, canUpdate])

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const params: Record<string, string|number> = { page, page_size: 50 }
      if (search) params.q = search
      if (statusFilter) params.status = statusFilter
      if (typeFilter) params.type = typeFilter
      const res = await dashboardApi.inventory(params)
      setDevices(res.devices ?? [])
      setTotal(res.total ?? 0)
      setTotalPages(res.totalPages ?? 1)
    } finally {
      setLoading(false)
    }
  }, [page, search, statusFilter, typeFilter, reloadKey])

  async function saveDevice(payload:DevicePayload) {
    if (editorDevice) await dashboardApi.updateDevice(editorDevice.id,payload)
    else await dashboardApi.createDevice(payload)
    setEditorDevice(undefined); setActionError(''); setReloadKey(key=>key+1)
  }

  async function deleteDevice() {
    if (!deleteTarget) return
    setSaving(true); setActionError('')
    try { await dashboardApi.deleteDevice(deleteTarget.id); setDeleteTarget(null); setSelectedId(null); setReloadKey(key=>key+1) }
    catch (err) { setActionError(err instanceof Error ? err.message : 'Unable to delete this device.') }
    finally { setSaving(false) }
  }

  useEffect(() => { load() }, [load])

  const statusColors: Record<string, string> = {
    online:  'text-emerald-300 border-emerald-400/30 bg-emerald-400/10',
    offline: 'text-rose-300 border-rose-400/30 bg-rose-400/10',
    unknown: 'text-slate-400 border-slate-600/30 bg-slate-400/10',
  }

  return (
    <div className="space-y-4">
      {/* Filters bar */}
      <div className="panel flex flex-wrap items-center gap-3 p-4">
        <div className="relative flex-1 min-w-48">
          <Search className="absolute left-3 top-1/2 -translate-y-1/2 text-slate-600" size={14}/>
          <input value={search} onChange={e=>{setSearch(e.target.value);setPage(1)}}
            placeholder="Search hostname or IP…"
            className="w-full rounded-lg border border-white/8 bg-black/20 py-2 pl-9 pr-3 text-sm outline-none focus:border-emerald-400/40"/>
        </div>
        <div className="flex items-center gap-2">
          <Filter size={14} className="text-slate-500"/>
          <select value={statusFilter} onChange={e=>{setStatusFilter(e.target.value);setPage(1)}}
            className="rounded-lg border border-white/8 bg-[#0c1716] px-3 py-2 text-sm text-slate-300 outline-none focus:border-emerald-400/40">
            <option value="">All statuses</option>
            <option value="online">Online</option>
            <option value="offline">Offline</option>
            <option value="unknown">Unknown</option>
          </select>
          <input value={typeFilter} onChange={e=>{setTypeFilter(e.target.value);setPage(1)}}
            placeholder="Filter by type…"
            className="rounded-lg border border-white/8 bg-black/20 px-3 py-2 text-sm text-slate-300 outline-none focus:border-emerald-400/40 w-36"/>
        </div>
        <div className="ml-auto flex items-center gap-2 text-xs text-slate-500">
          {loading ? <RefreshCw size={13} className="animate-spin"/> : null}
          <span>{total} device{total !== 1 ? 's' : ''}</span>
        </div>
        {canCreate&&<button onClick={()=>{setActionError('');setSelectedId(null);setEditorDevice(null)}} className="inline-flex items-center gap-2 rounded-lg bg-[#d6ff8a] px-3.5 py-2 text-xs font-bold text-[#10150b] transition hover:bg-[#e2ffad]"><Plus size={15}/> Add device</button>}
      </div>
      {actionError&&!deleteTarget&&<div role="alert" className="flex items-center gap-2 rounded-lg border border-rose-400/20 bg-rose-400/8 px-4 py-3 text-sm text-rose-300"><AlertTriangle size={15}/>{actionError}</div>}

      {/* Table */}
      <div className="panel overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full min-w-[1020px] text-left text-sm">
            <thead className="bg-black/10 text-[11px] uppercase tracking-wider text-slate-500">
              <tr>
                <th className="px-4 py-3">Hostname</th>
                <th className="px-4 py-3">Address</th>
                <th className="px-4 py-3">Type</th>
                <th className="px-4 py-3">Location</th>
                <th className="px-4 py-3">Status</th>
                <th className="px-4 py-3">RTT</th>
                <th className="px-4 py-3">Interfaces</th>
                <th className="px-4 py-3">Alarms</th>
                <th className="px-4 py-3">Last poll</th>
                {canManageDevices&&<th className="px-4 py-3 text-right">Manage</th>}
              </tr>
            </thead>
            <tbody>
              {devices.map(device => (
                <tr key={device.id}
                  onClick={() => setSelectedId(device.id)}
                  className="cursor-pointer border-t border-white/[.05] transition hover:bg-white/[.025]">
                  <td className="px-4 py-3 font-medium text-slate-200">{device.hostname}</td>
                  <td className="px-4 py-3 font-mono text-xs text-slate-400">{device.ipAddress}</td>
                  <td className="px-4 py-3 text-slate-400">{device.deviceType}</td>
                  <td className="px-4 py-3 text-slate-400">{device.location}</td>
                  <td className="px-4 py-3">
                    <span className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-medium ${statusColors[device.status] ?? statusColors.unknown}`}>
                      <span className="size-1.5 rounded-full bg-current"/>
                      {device.status}
                    </span>
                  </td>
                  <td className="px-4 py-3 text-slate-400">{device.rttMs != null ? `${device.rttMs.toFixed(1)} ms` : '—'}</td>
                  <td className="px-4 py-3 text-xs">
                    <span className="text-emerald-400">{device.upInterfaces}↑</span>
                    {device.downInterfaces > 0 && <span className="ml-1 text-rose-400">{device.downInterfaces}↓</span>}
                  </td>
                  <td className="px-4 py-3">
                    {device.openAlarms > 0
                      ? <span className="inline-flex items-center gap-1 rounded bg-amber-400/10 px-2 py-0.5 text-xs text-amber-300"><AlertTriangle size={11}/>{device.openAlarms}</span>
                      : <span className="text-xs text-slate-600">—</span>}
                  </td>
                  <td className="px-4 py-3 text-xs text-slate-600">{device.lastPoll ? formatTime(device.lastPoll) : '—'}</td>
                  {canManageDevices&&<td className="px-4 py-3"><div className="flex justify-end gap-1">
                    {canUpdate&&<button aria-label={`Edit ${device.hostname}`} title="Edit device" onClick={event=>{event.stopPropagation();setActionError('');setSelectedId(null);setEditorDevice(device)}} className="grid size-8 place-items-center rounded-lg border border-white/8 text-slate-500 hover:border-[#d6ff8a]/30 hover:text-[#d6ff8a]"><Pencil size={14}/></button>}
                    {canDelete&&<button aria-label={`Delete ${device.hostname}`} title="Delete device" onClick={event=>{event.stopPropagation();setActionError('');setDeleteTarget(device)}} className="grid size-8 place-items-center rounded-lg border border-white/8 text-slate-500 hover:border-rose-400/30 hover:text-rose-300"><Trash2 size={14}/></button>}
                  </div></td>}
                </tr>
              ))}
            </tbody>
          </table>
          {!loading && !devices.length && <div className="p-12 text-center text-sm text-slate-500">No devices match the current filters.</div>}
        </div>

        {/* Pagination */}
        {totalPages > 1 && (
          <div className="flex items-center justify-between border-t border-white/8 px-4 py-3">
            <button disabled={page <= 1} onClick={() => setPage(p => p-1)}
              className="flex items-center gap-1 rounded-lg border border-white/8 px-3 py-1.5 text-xs text-slate-400 disabled:opacity-40 hover:border-emerald-400/30 hover:text-emerald-300 transition">
              <ChevronLeft size={14}/> Previous
            </button>
            <span className="text-xs text-slate-500">Page {page} of {totalPages}</span>
            <button disabled={page >= totalPages} onClick={() => setPage(p => p+1)}
              className="flex items-center gap-1 rounded-lg border border-white/8 px-3 py-1.5 text-xs text-slate-400 disabled:opacity-40 hover:border-emerald-400/30 hover:text-emerald-300 transition">
              Next <ChevronRight size={14}/>
            </button>
          </div>
        )}
      </div>

      {selectedId != null && (
        <DeviceDetailPanel deviceId={selectedId} onClose={() => setSelectedId(null)} canResolveAlarms={canResolveAlarms}/>
      )}
      {editorDevice !== undefined&&((editorDevice===null&&canCreate)||(editorDevice!==null&&canUpdate))&&<DeviceEditor device={editorDevice} models={models} onClose={()=>setEditorDevice(undefined)} onSave={saveDevice}/>}
      {deleteTarget&&<div className="fixed inset-0 z-[60] grid place-items-center bg-black/70 p-4 backdrop-blur-sm"><section role="alertdialog" aria-modal="true" className="w-full max-w-md rounded-2xl border border-white/10 bg-[#0c1210] p-6 shadow-2xl"><div className="flex items-start gap-3"><div className="grid size-10 shrink-0 place-items-center rounded-xl bg-rose-400/10 text-rose-300"><Trash2 size={18}/></div><div><h2 className="font-semibold text-white">Delete {deleteTarget.hostname}?</h2><p className="mt-2 text-sm leading-6 text-slate-400">This removes the device from inventory and deletes its stored topology links. This action cannot be undone.</p></div></div>{actionError&&<p role="alert" className="mt-4 text-sm text-rose-300">{actionError}</p>}<div className="mt-6 flex justify-end gap-2"><button onClick={()=>setDeleteTarget(null)} className="rounded-lg border border-white/10 px-4 py-2 text-sm text-slate-400 hover:text-white">Cancel</button><button disabled={saving} onClick={deleteDevice} className="inline-flex items-center gap-2 rounded-lg bg-rose-400 px-4 py-2 text-sm font-bold text-[#1b090c] hover:bg-rose-300 disabled:opacity-50">{saving&&<RefreshCw size={14} className="animate-spin"/>}Delete device</button></div></section></div>}
    </div>
  )
}
