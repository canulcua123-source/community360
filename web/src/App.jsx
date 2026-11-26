import React,{useEffect,useRef,useState} from 'react'
import {api,num,rate,useResource,useStream} from './data'
import {Card,Overview,Table} from './display'
import Login from './Login'
import {Brand,Icon} from './ui'
import Live from './Live'
import History from './History'

export {Login}
const phases=[
  ['1 · Análisis y modelado','Diccionario, comparativa SQL/NoSQL y modelo documental','Entrega de fase 1. El análisis inicial del segundo CSV quedó pendiente.'],
  ['2 · Limpieza y carga','Depuración, privacidad y cuarentena','Calidad del lote y distribución geográfica'],
  ['3 · Autenticación','Acceso protegido y cierre de sesión','Login, sesión de lectura y carpeta Auth de Postman'],
  ['4 · API REST','Históricos y administración de interacciones','Histórico y carpeta Interacciones de Postman'],
  ['5 · WebSockets','Cambios sin recargar la página','Conexión y consola de eventos en Tiempo real'],
  ['6 · Dashboard','Indicadores dinámicos e históricos','Tiempo real e Histórico, con definiciones y tablas']
]
function Synthesis({quality:r}) {
  const d=r.data || {}, summary=[['Usuarios del lote',num(d.usuarios),'padrón completo'],['Recibidas',num(d.interacciones_recibidas),'interacciones'],['Aceptadas',num(d.aceptadas),'con usuario válido'],['Cuarentena',num(d.cuarentena),'rechazadas con motivo'],['Tasa de cuarentena',rate(d.tasa_cuarentena),'de las recibidas']]
  const reasons=(d.motivos || []).map(m=>[m.motivo,num(m.total)])
  return <><div className="section-title"><h2>Síntesis</h2></div>
    <section className="intro"><h3>Alcance del proyecto</h3><p>Community 360 integra el padrón y las interacciones para identificar patrones de participación, detectar riesgo de abandono y orientar la planeación de eventos y la moderación.</p><p>El enunciado pide una aplicación con persistencia en la nube, privacidad geográfica y acceso autenticado. El PDF técnico y la demostración deben relacionar las peticiones REST, los cambios por WebSocket y su efecto en el dashboard.</p>
    <ol className="flow" aria-label="Flujo de datos">{['CSV','ETL Go','Capella','API Go','REST/WS','Dashboard'].map(v=><li key={v}>{v}</li>)}</ol></section>
    <Card title="Calidad del lote" resource={r} n={d.interacciones_recibidas} definition="Lote = último lote ETL del padrón. Aceptadas = interacciones de ese lote que siguen en la base. La cuarentena agrupa los rechazos por motivo. Su tasa divide los rechazos entre los registros recibidos." headers={['Indicador o motivo','Valor']} rows={r.data?[...summary.map(v=>v.slice(0,2)),...reasons]:[]}><Overview main={summary.slice(0,4)} split={{title:'Resultado de las interacciones recibidas',parts:[{label:'Aceptadas',value:d.aceptadas,color:'good'},{label:'Cuarentena',value:d.cuarentena,color:'warn'}]}} groups={[['Motivos de cuarentena',reasons],['Lote cargado',[['Identificador',<code>{d.lote}</code>]]]].filter(g=>g[1].length>0)}/></Card>
    <section className="intro"><h3>Trazabilidad de requisitos</h3><Table title="Fases del proyecto" headers={['Fase','Requisito','Dónde se ve']} rows={phases}/></section></>
}

const sections={sintesis:'Síntesis',vivo:'Tiempo real',historico:'Histórico'}
function selected(){const k=location.hash.slice(1);return Object.hasOwn(sections,k)?k:'sintesis'}
function Dashboard({user,onEnd}) {
  const quality=useResource('/estadisticas/calidad'), stream=useStream()
  const [section,setSection]=useState(selected),[logout,setLogout]=useState('ready')
  const refreshQuality=quality.retry
  useEffect(()=>{
    if(stream.version===null) return
    const timer=setTimeout(refreshQuality,350)
    return ()=>clearTimeout(timer)
  },[stream.version,refreshQuality])
  useEffect(()=>{const select=()=>setSection(selected());window.addEventListener('hashchange',select);return ()=>window.removeEventListener('hashchange',select)},[])
  async function leave(){setLogout('busy');try{await api('/auth/logout',{method:'POST'});onEnd()}catch{setLogout('error')}}
  return <><a href="#principal" className="skip" onClick={e=>{e.preventDefault();document.getElementById('principal').focus()}}>Saltar al contenido</a>
    <header className="top"><Brand/><div className="account"><span>{user.usuario} · {user.rol}</span><button onClick={leave} disabled={logout==='busy'} className="exit"><Icon name="exit"/>{logout==='busy'?'Cerrando…':'Cerrar sesión'}</button></div></header>
    {logout==='error' && <p role="alert">No se pudo cerrar la sesión. Inténtalo de nuevo.</p>}
    <div className="shell"><aside><div className="nav-label">Navegación</div><nav aria-label="Secciones">{Object.entries(sections).map(([key,label])=><a key={key} href={'#'+key} aria-current={section===key?'page':undefined}><Icon name={key}/>{label}</a>)}</nav></aside>
    <main id="principal" tabIndex={-1}><h1>Consola de análisis</h1><div className="coverage"><Icon name="info"/><div>Los indicadores de interacciones describen <strong>{num(quality.data?.aceptadas)}</strong> de <strong>{num(quality.data?.interacciones_recibidas)}</strong> registros. <small>La cobertura corresponde al lote ETL.</small>{quality.phase==='error' && <button onClick={quality.retry}>Reintentar cobertura</button>}</div></div>
    {section==='sintesis'?<Synthesis quality={quality}/>:section==='vivo'?<Live stream={stream}/>:<History/>}</main></div></>
}
export default function App(){
  const [user,setUser]=useState(null),[phase,setPhase]=useState('loading'),[attempt,setAttempt]=useState(0)
  const generation=useRef(0)
  function end(){generation.current++;window.history.replaceState(null,'','/login');setUser(null);setPhase('login')}
  function enter(u){window.history.replaceState(null,'','/dashboard'+location.hash);setUser(u);setPhase('ready')}
  useEffect(()=>{
    const ctrl=new AbortController(),version=generation.current
    window.addEventListener('session-ended',end)
    if(location.pathname==='/login') setPhase('login')
    else api('/auth/me',{signal:ctrl.signal}).then(u=>{if(!ctrl.signal.aborted && version===generation.current)enter(u)}).catch(()=>{if(!ctrl.signal.aborted && version===generation.current)setPhase('error')})
    return ()=>{ctrl.abort();window.removeEventListener('session-ended',end)}
  },[attempt])
  if(phase==='login') return <Login onSuccess={enter}/>
  if(phase==='ready') return <Dashboard user={user} onEnd={end}/>
  return <main className="auth"><div className="card login"><Brand/>{phase==='loading'?<p role="status">Consultando sesión…</p>:<><p role="alert">No se pudo consultar la sesión.</p><button onClick={()=>{setPhase('loading');setAttempt(attempt+1)}}>Reintentar</button></>}</div></main>
}
