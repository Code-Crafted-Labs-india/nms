import { useCallback, useEffect, useState } from 'react'
import type { ReactNode } from 'react'
import { Activity, AlertTriangle, Bell, ClipboardList, FileCode2, LayoutDashboard, LogOut, Network, Play, Radio, RefreshCw, Server, ShieldAlert, ShieldCheck, Zap } from 'lucide-react'
import { ApiError, dashboardApi, type AuthSession, type DashboardData, type MonitoringMode, type MonitoringModeState } from './api'
import { Login } from './components/auth/Login'
import { Alerts, NotificationPolicyView } from './components/alerts'
import { AccessControlView, AuditView } from './components/admin'
import { Overview, TopologyMap } from './components/dashboard'
import { InventoryView } from './components/inventory'
import { ConfigurationRunPage, ConfigurationTemplatesPage } from './configuration'
import { formatTime } from './utils/format'

type View = 'overview' | 'topology' | 'alerts' | 'inventory' | 'configurationTemplates' | 'configurationRun' | 'notifications' | 'audit' | 'access'
const emptyDashboard: DashboardData = {
  generatedAt: '', overview: { monitored: 0, online: 0, offline: 0, openAlerts: 0 },
  devices: [], events: [], latency: [], cpu: [], memory: [], topology: [],
}

// ────────────────────────── APP ROOT ──────────────────────────
export default function App() {
  const [authenticated, setAuthenticated] = useState<boolean|null>(null)
  const [session, setSession] = useState<AuthSession|null>(null)
  const [data, setData] = useState(emptyDashboard)
  const [view, setView] = useState<View>('overview')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [monitoringMode, setMonitoringMode] = useState<MonitoringMode|null>(null)
  const [modeState, setModeState] = useState<MonitoringModeState|null>(null)
  const [changingMode, setChangingMode] = useState(false)

  const load = useCallback(async () => {
    if (!session?.permissions.includes('dashboard.read')) return
    setLoading(true)
    try { setData(await dashboardApi.dashboard()); setError('') }
    catch (err) {
      if (err instanceof ApiError && err.status===401) { setAuthenticated(false); setSession(null) }
      else setError('Telemetry service is temporarily unavailable.')
    }
    finally { setLoading(false) }
  }, [session])

  useEffect(()=>{ dashboardApi.session().then(current=>{setSession(current);setAuthenticated(true)}).catch(()=>{setSession(null);setAuthenticated(false)}) },[])
  useEffect(()=>{
    if(!authenticated||!session?.permissions.includes('monitoring_mode.read')) return
    dashboardApi.monitoringMode().then(result=>{setMonitoringMode(result.mode);setModeState(result)}).catch(()=>setError('Unable to read the active device mode.'))
  },[authenticated,session])
  useEffect(()=>{ if(!authenticated||!session?.permissions.includes('dashboard.read'))return; const first=window.setTimeout(load,0); const id=window.setInterval(load,15000); return()=>{ window.clearTimeout(first); window.clearInterval(id) } },[authenticated,session,load])

  const hasPermission = (permission:string) => session?.permissions.includes(permission) ?? false
  const nav: {id:View,label:string,icon:ReactNode,count?:number}[] = [
    ...(hasPermission('dashboard.read')?[{id:'overview' as View,label:'Operations',icon:<LayoutDashboard size={18}/>}]:[]),
    ...(hasPermission('dashboard.read')?[{id:'topology' as View,label:'Network topology',icon:<Network size={18}/>,count:data.topology.length}]:[]),
    ...(hasPermission('inventory.read')?[{id:'inventory' as View,label:'Fleet inventory',icon:<Server size={18}/>,count:data.overview.monitored}]:[]),
    ...(hasPermission('configuration.read')?[{id:'configurationTemplates' as View,label:'Configuration templates',icon:<FileCode2 size={18}/>}]:[]),
    ...(hasPermission('configuration.read')?[{id:'configurationRun' as View,label:'Run configuration',icon:<Play size={18}/>}]:[]),
    ...(hasPermission('dashboard.read')?[{id:'alerts' as View,label:'Active alerts',icon:<AlertTriangle size={18}/>,count:data.overview.openAlerts}]:[]),
    ...(hasPermission('alarms.maintenance.manage')||hasPermission('notifications.manage')?[{id:'notifications' as View,label:'Alarm operations',icon:<Bell size={18}/>}]:[]),
    ...(hasPermission('audit.read')?[{id:'audit' as View,label:'Audit events',icon:<ClipboardList size={18}/>}]:[]),
    ...(hasPermission('roles.manage')&&hasPermission('users.manage')?[{id:'access' as View,label:'Access control',icon:<ShieldAlert size={18}/>}]:[]),
  ]
  const activeView = nav.some(item=>item.id===view)?view:nav[0]?.id??'overview'

  async function changeMode(nextMode:MonitoringMode) {
    if (!hasPermission('monitoring_mode.manage')||!monitoringMode || nextMode===monitoringMode || changingMode) return
    const targetCount=nextMode==='test'?modeState?.testDeviceCount??0:modeState?.liveDeviceCount??0
    const scope = nextMode==='test'
      ? `This will poll ${targetCount} monitored mock device${targetCount===1?'':'s'}.`
      : `This will stop mock polling and begin polling ${targetCount} monitored real device${targetCount===1?'':'s'}.`
    if (!window.confirm(`Switch NMS to ${nextMode.toUpperCase()} mode? ${scope} Changes reach collectors within about 15 seconds.`)) return
    setChangingMode(true); setError('')
    try {
      const result=await dashboardApi.setMonitoringMode(nextMode)
      setMonitoringMode(result.mode)
      setModeState(result)
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to change device mode.')
    } finally { setChangingMode(false) }
  }

  if(authenticated===null) return <div className="grid min-h-screen place-items-center bg-[#07100f] text-emerald-300"><RefreshCw className="animate-spin"/></div>
  if(!authenticated) return <Login onAuthenticated={current=>{setSession(current);setMonitoringMode(null);setModeState(null);setAuthenticated(true)}}/>

  async function signOut() {
    try {
      await dashboardApi.logout()
      setSession(null);setMonitoringMode(null);setModeState(null);setAuthenticated(false)
    }
    catch (err) { setError(err instanceof Error ? err.message : 'Unable to terminate the server session.') }
  }

  return (
    <div className="min-h-screen bg-[#07100f] text-slate-300">
      {/* Sidebar */}
      <aside className="fixed inset-y-0 left-0 z-20 hidden w-64 flex-col border-r border-white/7 bg-[#091312] lg:flex">
        <div className="flex h-20 items-center gap-3 border-b border-white/7 px-5">
          <img src="/ccl-logo-dark.png" alt="Code Crafted Labs" className="size-10 rounded-full object-cover" />
          <div><p className="text-xs font-bold tracking-wide text-white">CODE CRAFTED LABS</p><p className="text-[10px] uppercase tracking-[.18em] text-[#d6ff8a]">NMS · Command center</p></div>
        </div>
        <nav className="min-h-0 flex-1 overflow-y-auto p-4">
          <p className="px-3 py-3 text-[10px] font-bold uppercase tracking-[.2em] text-slate-600">Monitor</p>
          {nav.map(item=>(
            <button key={item.id} onClick={()=>setView(item.id)}
              className={`mb-1 flex w-full items-center gap-3 rounded-lg px-3 py-2.5 text-sm transition ${activeView===item.id?'bg-emerald-400/10 text-emerald-300':'text-slate-500 hover:bg-white/[.035] hover:text-slate-300'}`}>
              {item.icon}<span className="flex-1 text-left">{item.label}</span>
              {item.count!=null&&<span className="rounded bg-black/20 px-1.5 py-0.5 text-[10px]">{item.count}</span>}
            </button>
          ))}
          {/* Alarm matrix badge */}
          <div className="mt-4 rounded-xl border border-amber-400/20 bg-amber-400/5 p-3">
            <div className="flex items-center gap-2 text-xs font-semibold text-amber-300"><Zap size={13}/>Alarm rules active</div>
            <p className="mt-1.5 text-[10px] leading-relaxed text-slate-500">6 strategies: device-down, link-state, admin/oper mismatch, high CPU, high memory, SNMP failure</p>
          </div>
        </nav>
        <div className="mt-auto border-t border-white/7 p-4">
          <p className="mb-3 px-2 text-[10px] leading-4 tracking-wide text-slate-600">A network operations platform by <span className="text-slate-400">Code Crafted Labs</span></p>
          <div className="mb-3 flex items-center gap-3 rounded-lg bg-white/[.025] p-3">
            <div className="grid size-8 place-items-center rounded-full bg-emerald-400/10 text-emerald-300"><ShieldCheck size={16}/></div>
            <div><p className="text-xs font-medium text-slate-300">{session?.username??'Operator'}</p><p className="text-[10px] text-emerald-400">{session?.role??'Authenticated'} · secure session</p></div>
          </div>
          <button onClick={signOut} className="flex w-full items-center gap-2 px-3 py-2 text-xs text-slate-500 hover:text-rose-300"><LogOut size={15}/>Terminate session</button>
        </div>
      </aside>

      {/* Main content */}
      <div className="lg:pl-64">
        <header className="sticky top-0 z-10 flex h-20 items-center gap-4 border-b border-white/7 bg-[#07100f]/90 px-5 backdrop-blur-xl sm:px-8">
          <div className="lg:hidden flex items-center gap-2"><img src="/ccl-logo-dark.png" alt="Code Crafted Labs" className="size-8 rounded-full object-cover"/><Radio className="text-[#d6ff8a]"/></div>
          <div className="flex-1"/>
          {hasPermission('monitoring_mode.read')&&<label className="flex items-center gap-2 text-xs">
            <span className="hidden text-slate-500 sm:inline">Device mode</span>
            <select aria-label="Device mode" value={monitoringMode ?? ''} disabled={!monitoringMode||changingMode||!hasPermission('monitoring_mode.manage')}
              onChange={event=>changeMode(event.target.value as MonitoringMode)}
              className={`rounded-lg border px-3 py-2 text-xs font-semibold outline-none ${monitoringMode==='production'?'border-rose-400/40 bg-rose-400/10 text-rose-200':'border-emerald-400/30 bg-emerald-400/10 text-emerald-200'} disabled:opacity-60`}>
              <option value="test">TEST · mock devices</option>
              <option value="production">PRODUCTION · real devices</option>
            </select>
          </label>}
          {hasPermission('dashboard.read')&&<button onClick={load} aria-label="Refresh dashboard" className="grid size-9 place-items-center rounded-lg border border-white/8 text-slate-500 hover:text-emerald-300">
            <RefreshCw className={loading?'animate-spin':''} size={16}/>
          </button>}
          {hasPermission('dashboard.read')&&<div className="hidden items-center gap-2 text-xs text-slate-500 sm:flex">
            <span className="size-2 rounded-full bg-emerald-400 shadow-[0_0_8px_#34d399]"/>Pipeline connected
          </div>}
        </header>
        <nav aria-label="Mobile primary navigation" className="flex gap-1 overflow-x-auto border-b border-white/7 px-3 py-2 lg:hidden">
          {nav.map(item=><button key={item.id} onClick={()=>setView(item.id)} className={`shrink-0 rounded-lg px-3 py-2 text-xs font-medium whitespace-nowrap transition ${activeView===item.id?'bg-emerald-400/10 text-emerald-300':'text-slate-500 hover:bg-white/[.035] hover:text-slate-300'}`}>{item.label}</button>)}
        </nav>

        <main className="mx-auto max-w-[1500px] p-5 sm:p-8">
          {!nav.length?<section className="panel p-8 text-center"><h1 className="text-lg font-semibold text-white">No permissions assigned</h1><p className="mt-2 text-sm text-slate-400">Contact an administrator to request access to NMS modules.</p></section>:<>
          <div className="mb-7 flex flex-wrap items-end justify-between gap-3">
            <div>
              <p className="mb-2 flex items-center gap-2 text-xs font-semibold uppercase tracking-[.18em] text-emerald-400"><Activity size={13}/>{activeView==='configurationTemplates'||activeView==='configurationRun'?'Switch configuration':'Live telemetry'}</p>
              <h1 className="text-2xl font-semibold tracking-tight text-white">{nav.find(item=>item.id===activeView)?.label}</h1>
              <p className="mt-1 text-xs text-slate-500">{activeView==='configurationTemplates'||activeView==='configurationRun'?'Template-based change planning · commands are not sent to devices':monitoringMode==='test'?`Test mode · ${modeState?.testDeviceCount??'…'} monitored mock devices`:monitoringMode==='production'?`Production mode · ${modeState?.liveDeviceCount??'…'} monitored real devices`:'Reading active device mode…'}</p>
            </div>
            <p className="text-xs text-slate-600">Last synchronized {formatTime(data.generatedAt)}</p>
          </div>
          {error&&<div role="alert" className="mb-4 flex items-center gap-2 rounded-lg border border-amber-400/20 bg-amber-400/8 p-3 text-sm text-amber-200"><AlertTriangle size={16}/>{error}</div>}
          {activeView==='overview'&&hasPermission('dashboard.read')&&<Overview key={session?.username??'operator'} data={data} canCustomize={hasPermission('dashboard.manage')}/>}
          {activeView==='topology'&&hasPermission('dashboard.read')&&<TopologyMap data={data}/>}
          {activeView==='inventory'&&hasPermission('inventory.read')&&<InventoryView key={monitoringMode ?? 'loading'} permissions={session?.permissions??[]}/>}
          {activeView==='configurationTemplates'&&hasPermission('configuration.read')&&<ConfigurationTemplatesPage canManage={hasPermission('configuration.templates.manage')}/>}
          {activeView==='configurationRun'&&hasPermission('configuration.read')&&<ConfigurationRunPage canCreatePlan={hasPermission('configuration.plan.create')} canExecutePlan={hasPermission('configuration.execute')}/>}
          {activeView==='alerts'&&hasPermission('dashboard.read')&&<Alerts events={data.events} permissions={session?.permissions??[]} onChanged={load}/>}
          {activeView==='notifications'&&(hasPermission('alarms.maintenance.manage')||hasPermission('notifications.manage'))&&<NotificationPolicyView canManage={hasPermission('alarms.maintenance.manage')||hasPermission('notifications.manage')}/>}
          {activeView==='audit'&&hasPermission('audit.read')&&<AuditView/>}
          {activeView==='access'&&hasPermission('roles.manage')&&hasPermission('users.manage')&&<AccessControlView permissions={session?.permissions??[]} username={session?.username??''}/>}
          </>}
        </main>
      </div>
    </div>
  )
}
