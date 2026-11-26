import React,{useRef,useState} from 'react'
import {api} from './data'
import {Brand,Icon} from './ui'
import {Glyph} from './icons'

// Las seis plataformas del archivo de datos. Es una ilustración: no representa cantidades.
const platforms=['Telegram','Discord','TikTok','Instagram','Facebook','Twitter/X']
function Orbit() {
  const c=240, nodes=platforms.map((name,i)=>{
    const a=(i*60-90)*Math.PI/180, r=i%2?126:176
    return {name,x:c+r*Math.cos(a),y:c+r*Math.sin(a),i}
  })
  return <svg className="orbit" viewBox="0 0 480 480" aria-hidden="true" focusable="false">
    {[70,126,176].map(r=><circle key={r} className="ring" cx={c} cy={c} r={r}/>)}
    {nodes.map(n=><g key={n.name}><line className="link" x1={n.x} y1={n.y} x2={c} y2={c}/><line className={'pulse p'+n.i} x1={n.x} y1={n.y} x2={c} y2={c} pathLength="100"/></g>)}
    <circle className="core" cx={c} cy={c} r="44"/><text className="core-text" x={c} y={c+9}>360</text>
    {nodes.map(n=><g key={n.name} className={'node n'+n.i}><circle cx={n.x} cy={n.y} r="23"/><svg x={n.x-12} y={n.y-12} width="24" height="24"><Glyph id={n.name}/></svg><text x={n.x} y={n.y+(n.y<c-60?-32:43)}>{n.name}</text></g>)}
  </svg>
}

const messages={401:'Usuario o contraseña incorrectos.',429:'Demasiados intentos. Espera un momento y vuelve a probar.',503:'La base de datos no responde. Tus datos no son el problema.'}
export default function Login({onSuccess}) {
  const [busy,setBusy]=useState(false),[error,setError]=useState(''),[visible,setVisible]=useState(false),[caps,setCaps]=useState(false)
  const password=useRef(null)
  async function submit(e) {
    e.preventDefault()
    const form=new FormData(e.currentTarget)
    setBusy(true);setError('')
    try {
      const user=await api('/auth/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({usuario:form.get('usuario'),password:form.get('password')})})
      onSuccess(user)
    } catch(err) {
      setError('No se pudo iniciar sesión. '+(messages[err.status] ?? 'No hay conexión con el servidor.'))
      if(err.status===401) password.current?.select()
    } finally {setBusy(false)}
  }
  const detectCaps=e=>setCaps(Boolean(e.getModifierState?.('CapsLock')))
  return <main className="login-split">
    <section className="login-art" aria-label="Community 360">
      <Brand/>
      <Orbit/>
      <div className="login-copy"><p className="lead">Seis plataformas, una sola consola.</p><p>Participación, riesgo de abandono y temas de la comunidad, con los datos en la nube y los cambios en vivo.</p>
      <ol className="flow">{['CSV','ETL Go','Capella','API Go','Dashboard'].map(v=><li key={v}>{v}</li>)}</ol></div>
    </section>
    <section className="login-panel"><div className="login-box">
      <div className="login-mobile"><Brand/></div>
      <h1>Iniciar sesión</h1><p className="sub">Entra con tu cuenta de la consola.</p>
      <form onSubmit={submit} aria-busy={busy}>
        <div className="field"><label htmlFor="usuario">Usuario</label>
          <div className="control"><Icon name="user"/><input id="usuario" name="usuario" autoComplete="username" autoCapitalize="none" spellCheck="false" maxLength={32} required autoFocus aria-describedby={error?'login-error':undefined}/></div></div>
        <div className="field"><label htmlFor="password">Contraseña</label>
          <div className="control"><Icon name="lock"/><input ref={password} id="password" name="password" type={visible?'text':'password'} autoComplete="current-password" autoCapitalize="none" spellCheck="false" maxLength={128} required onKeyDown={detectCaps} onKeyUp={detectCaps} onBlur={()=>setCaps(false)} aria-describedby={caps?'caps':error?'login-error':undefined}/>
            <button type="button" className="reveal" aria-label={visible?'Ocultar contraseña':'Mostrar contraseña'} aria-pressed={visible} onClick={()=>setVisible(!visible)}><Icon name={visible?'eyeOff':'eye'}/></button></div>
          {caps && <p id="caps" className="hint" role="status"><Icon name="caps"/> Bloq Mayús está activado.</p>}</div>
        {error && <p id="login-error" role="alert" className="alert"><Icon name="alert"/><span>{error}</span></p>}
        <button className="primary" disabled={busy}>{busy && <span className="spinner" aria-hidden="true"/>}{busy?'Iniciando sesión…':'Iniciar sesión'}</button>
      </form>
      <p className="foot"><Icon name="shield"/> La sesión se cierra tras 30 minutos sin actividad.</p>
    </div></section>
  </main>
}
