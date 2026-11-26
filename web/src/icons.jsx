import React from 'react'
import {siTelegram,siDiscord,siTiktok,siInstagram,siFacebook,siX} from 'simple-icons'
import {Palette,Scale,CalendarDays,Gamepad2,Laugh,PawPrint,ShieldCheck,Music,Megaphone,PenTool,Radio,Paintbrush,BookOpen,Feather,Drama,MessageSquare,MessageCircle,ListChecks,Heart,CalendarCheck,CircleDashed,Tag,Users,UserCheck,Activity,Percent,Smile,Clock,Gauge,Grid3x3,MapPin,Hourglass,Terminal,ChartLine,Cake,UserPlus,Database,ListOrdered,TriangleAlert,Frown,Meh,Moon,Share2,Hash} from 'lucide'

// [nombre visible, ícono]. Solo cambia la presentación: las claves del servidor no se tocan.
const brand=(si,color)=>({brand:si.path,color})
const map={
  Telegram:['Telegram',brand(siTelegram,'#26a5e4')],Discord:['Discord',brand(siDiscord,'#7c86f5')],TikTok:['TikTok',brand(siTiktok)],
  Instagram:['Instagram',brand(siInstagram,'#ff3d88')],Facebook:['Facebook',brand(siFacebook,'#2f86ff')],'Twitter/X':['Twitter/X',brand(siX)],
  arte_comisiones:['Arte y comisiones',Palette],reglas_moderacion:['Reglas y moderación',Scale],eventos_convenciones:['Eventos y convenciones',CalendarDays],videojuegos:['Videojuegos',Gamepad2],memes_humor:['Memes y humor',Laugh],fursuits:['Fursuits',PawPrint],seguridad_privacidad:['Seguridad y privacidad',ShieldCheck],musica:['Música',Music],
  evento:['Evento',CalendarDays],humor:['Humor',Laugh],arte:['Arte',Palette],aviso:['Aviso',Megaphone],juegos:['Juegos',Gamepad2],reglas:['Reglas',Scale],
  'Arte digital':['Arte digital',PenTool],Videojuegos:['Videojuegos',Gamepad2],Convenciones:['Convenciones',CalendarDays],'Streaming/Contenido':['Streaming/Contenido',Radio],'Arte tradicional':['Arte tradicional',Paintbrush],'Cómics':['Cómics',BookOpen],Fursuit:['Fursuit',PawPrint],'Música':['Música',Music],'Escritura/Historias':['Escritura/Historias',Feather],Cosplay:['Cosplay',Drama],
  mensaje:['Mensaje',MessageSquare],comentario:['Comentario',MessageCircle],encuesta:['Encuesta',ListChecks],reaccion:['Reacción',Heart],rsvp_evento:['Asistencia a evento',CalendarCheck],otro:['Otro',CircleDashed]
}
const entry=key=>Object.hasOwn(map,key)?map[key]:null
export const nice=key=>entry(key)?.[0] ?? key
export const known=key=>entry(key)!==null
export function Glyph({id}) {
  const g=entry(id)?.[1]
  if(!g) return null
  return g.brand?<svg className="glyph brand-glyph" viewBox="0 0 24 24" aria-hidden="true" focusable="false" style={g.color?{color:g.color}:undefined}><path d={g.brand}/></svg>:<Lucide node={g}/>
}
// lucide usa nombres SVG con guion; React los quiere en camelCase.
const camel=a=>Object.fromEntries(Object.entries(a).map(([k,v])=>[k.replace(/-(.)/g,(_,c)=>c.toUpperCase()),v]))
export const Lucide=({node})=><svg className="glyph" viewBox="0 0 24 24" aria-hidden="true" focusable="false">{node.map(([tag,attrs],i)=>React.createElement(tag,{...camel(attrs),key:i}))}</svg>
export const Label=({id})=>id==null?'—':<span className="label"><Glyph id={id}/>{nice(id)}</span>

const cards={'Calidad del lote':Database,'Actividad de la comunidad':Activity,'Interacciones por tipo':MessageSquare,'Actividad por plataforma':Share2,'Temas y sentimiento':Smile,Etiquetas:Hash,'Participación por estatus':UserCheck,'Serie diaria':ChartLine,'Actividad por día y hora':Grid3x3,'Últimas interacciones':ListOrdered,'Consola de eventos':Terminal,'Resumen del padrón':Users,'Padrón por plataforma':Share2,'Padrón por interés':Heart,'Padrón por edad':Cake,'Altas mensuales':UserPlus,'Riesgo por plataforma e interés':TriangleAlert,'Distribución geográfica':MapPin,'Próximos a inactivo':Hourglass}
const kpis={'Por participante':Gauge,Cobertura:Percent,Periodo:CalendarDays,Activos:UserCheck,'En riesgo':TriangleAlert,Inactivos:Moon,Consentimiento:ShieldCheck,'Mensajes, mediana':MessageSquare,'Mensajes, media':MessageSquare,'Mensajes, p95':MessageSquare,'Mensajes, total':MessageSquare,'Fecha de referencia':CalendarDays,Interacciones:MessageSquare,Participantes:Users,'Interacciones por participante':Gauge,'Cobertura del padrón':Percent,'Sentimiento medio':Smile,'Con sentimiento':ListChecks,'Sentimiento negativo':Frown,'Sentimiento neutro':Meh,'Sentimiento positivo':Smile,'Primera interacción':Clock,'Última interacción':Clock,'Padrón':Users,'● Activo':UserCheck,'△ En riesgo':TriangleAlert,'□ Inactivo':Moon,'Tasa de riesgo':Percent,'Tasa de inactividad':Percent,'Con consentimiento':ShieldCheck,'Sin consentimiento':ShieldCheck,'Tasa de consentimiento':Percent,Artistas:Palette,'Estatus incongruentes':TriangleAlert,'Usuarios del lote':Users,Recibidas:Database,Aceptadas:ListChecks,Cuarentena:TriangleAlert,'Tasa de cuarentena':Percent}
const own=(o,k)=>Object.hasOwn(o,k)?<Lucide node={o[k]}/>:null
export const CardIcon=({title})=>own(cards,title)
export const KpiIcon=({name})=>own(kpis,name) ?? (name.startsWith('Mensajes en')?<Lucide node={MessageSquare}/>:null)


// Misma figura para el canvas de las gráficas.
const cache=new Map()
function path(g) {
  if(cache.has(g)) return cache.get(g)
  const p=new Path2D()
  if(g.brand) p.addPath(new Path2D(g.brand))
  else for(const [tag,a] of g) {
    const n=k=>Number(a[k] ?? 0)
    if(tag==='path') p.addPath(new Path2D(a.d))
    else if(tag==='circle') {p.moveTo(n('cx')+n('r'),n('cy'));p.arc(n('cx'),n('cy'),n('r'),0,Math.PI*2)}
    else if(tag==='line') {p.moveTo(n('x1'),n('y1'));p.lineTo(n('x2'),n('y2'))}
    else if(tag==='rect') p.roundRect(n('x'),n('y'),n('width'),n('height'),n('rx') || n('ry'))
    else if(tag==='ellipse') {p.moveTo(n('cx')+n('rx'),n('cy'));p.ellipse(n('cx'),n('cy'),n('rx'),n('ry'),0,0,Math.PI*2)}
    else if(tag==='polyline'||tag==='polygon') {const v=a.points.trim().split(/[\s,]+/).map(Number);p.moveTo(v[0],v[1]);for(let i=2;i<v.length;i+=2)p.lineTo(v[i],v[i+1]);if(tag==='polygon')p.closePath()}
  }
  cache.set(g,p)
  return p
}
export function drawGlyph(ctx,key,x,y,size,ink) {
  const g=entry(key)?.[1]
  if(!g) return
  ctx.save();ctx.translate(x,y);ctx.scale(size/24,size/24)
  if(g.brand){ctx.fillStyle=g.color ?? ink;ctx.fill(path(g))}
  else{ctx.strokeStyle=ink;ctx.lineWidth=2;ctx.lineCap='round';ctx.lineJoin='round';ctx.stroke(path(g))}
  ctx.restore()
}
