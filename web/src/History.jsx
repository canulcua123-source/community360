import React,{lazy,Suspense} from 'react'
import {useResource,num,rate,riskCell,statusLabels} from './data'
import {Card,Overview,Plot} from './display'
import {Label} from './icons'
const CityMap=lazy(()=>import('./Map'))

const stats=path=>'/estadisticas/'+path
function Summary() {
  const r=useResource(stats('resumen')), d=r.data || {}
  const fields=[['Padrón','total'],[statusLabels.activo,'activos'],[statusLabels.en_riesgo,'en_riesgo'],[statusLabels.inactivo,'inactivos'],['Tasa de riesgo','tasa_riesgo'],['Tasa de inactividad','tasa_inactividad'],['Con consentimiento','con_consentimiento'],['Sin consentimiento','sin_consentimiento'],['Tasa de consentimiento','tasa_consentimiento'],['Artistas','artistas'],['Sentimiento medio','sentimiento_promedio'],['Estatus incongruentes','estatus_incongruentes']]
  const rows=[...fields.map(([label,key])=>[label,(key.startsWith('tasa')?rate:num)(d[key])]),['Fecha de referencia',r.meta?.fecha_referencia ?? '—'],...['mediana','media','p95','total'].map(k=>['Mensajes en 30 días · '+k,num(d.mensajes_30d?.[k])])]
  const of=key=>num(d[key])+' de '+num(d.total), m=d.mensajes_30d || {}
  const main=[['Padrón',num(d.total),'usuarios'],['En riesgo',num(d.en_riesgo),rate(d.tasa_riesgo)+' del padrón'],['Consentimiento',rate(d.tasa_consentimiento),of('con_consentimiento')],['Sentimiento medio',num(d.sentimiento_promedio),'escala de −1 a 1']]
  const split={title:'Estatus de los usuarios',parts:[{label:'Activos · 0 a 14 días',value:d.activos,color:'good'},{label:'En riesgo · 15 a 60 días',value:d.en_riesgo,color:'warn'},{label:'Inactivos · más de 60 días',value:d.inactivos,color:'idle'}]}
  const groups=[['Mensajes en 30 días',[['Mediana',num(m.mediana),'por usuario'],['Media',num(m.media),'por usuario'],['Percentil 95',num(m.p95),'por usuario'],['Total',num(m.total),'mensajes']]],
    ['Perfil y privacidad',[['Artistas',num(d.artistas),'usuarios'],['Con consentimiento',num(d.con_consentimiento),'usuarios'],['Sin consentimiento',num(d.sin_consentimiento),'sin ubicación guardada']]],
    ['Verificación de los datos',[['Fecha de referencia',r.meta?.fecha_referencia ?? '—','última actividad registrada'],['Estatus incongruentes',num(d.estatus_incongruentes),'contra la regla de días']]]]
  return <Card title="Resumen del padrón" resource={r} n={d.total} wide headers={['Indicador','Valor']} rows={r.data?rows:[]} definition="Las tasas dividen los usuarios de cada grupo entre el padrón. La referencia es la última actividad máxima. Activo: 0–14 días, en riesgo: 15–60, inactivo: más de 60. Se contrasta esta regla con el estatus del archivo. La mediana limita el efecto de valores extremos y p95 usa el rango ⌈0.95 × n⌉."><Overview main={main} split={split} groups={groups}/></Card>
}
function Dimension({name,label}) {
  const r=useResource(stats('dimension/'+name)), items=r.data || []
  const series=Object.entries(statusLabels).map(([k,label],i)=>({label,color:['good','warn','idle'][i],values:items.map(v=>v[k])}))
  return <Card title={'Padrón por '+label} resource={r} n={r.data?.length} definition={'n indica los grupos de '+label+'. Cada barra suma los tres estatus. Tasa de riesgo = en riesgo / total del grupo.'} headers={[label,'Total',...Object.values(statusLabels),'Tasa de riesgo']} rows={items.map(v=>[<Label id={v.etiqueta}/>,num(v.total),num(v.activo),num(v.en_riesgo),num(v.inactivo),rate(v.tasa_riesgo)])}>
    <Plot title={'Estatus por '+label} labels={items.map(v=>v.etiqueta)} series={series}/>
  </Card>
}
function Monthly() {
  const r=useResource(stats('altas-mensuales')), items=r.data || []
  return <Card title="Altas mensuales" resource={r} n={r.data?.length} definition="Usuarios agrupados por mes de ingreso, incluidos meses con cero altas. El mes de la fecha de referencia es parcial. n indica meses." headers={['Mes','Altas','Periodo']} rows={items.map(v=>[v.mes,num(v.total),v.parcial?'Parcial':'Completo'])}>
    <Plot title="Altas mensuales" labels={items.map(v=>v.mes+(v.parcial?' *':''))} series={[{label:'Altas',values:items.map(v=>v.total)}]} partial={items.map(v=>v.parcial)}/>
    <p className="legend"><i className="key"/> Mes completo <i className="key partial"/> * Mes parcial</p>
  </Card>
}
function Risk() {
  const r=useResource(stats('riesgo-matriz')), d=r.data || {}, cells=d.celdas || []
  const byRow=new Map(cells.map(c=>[JSON.stringify([c.plataforma,c.interes]),c]))
  return <Card title="Riesgo por plataforma e interés" resource={r} n={d.celdas?.length} wide definition="Tasa de riesgo = usuarios en riesgo / n de la celda. Con menos de diez usuarios se oculta la tasa. n en la cabecera indica el número de celdas." headers={['Plataforma','Interés','Usuarios','△ En riesgo','Tasa']} rows={cells.map(v=>[<Label id={v.plataforma}/>,<Label id={v.interes}/>,num(v.n),num(v.en_riesgo),riskCell(v)])}>
    <div className="table-scroll" tabIndex={0} aria-label="Matriz de riesgo"><table className="matrix"><thead><tr><th>Plataforma</th>{d.columnas?.map(k=><th key={k} scope="col"><Label id={k}/></th>)}</tr></thead><tbody>{d.filas?.map(p=><tr key={p}><th scope="row"><Label id={p}/></th>{d.columnas?.map(k=>{
      const cell=byRow.get(JSON.stringify([p,k]))
      return <td key={k} className="risk" style={{'--intensity':(Number.isFinite(cell?.tasa)?cell.tasa*55:0)+'%'}}>{riskCell(cell)}</td>
    })}</tr>)}</tbody></table></div><p className="legend">Riesgo <span className="ramp"/> 0 – 100 % · n&lt;10 indica muestra insuficiente</p>
  </Card>
}
function Geo() {
  const r=useResource(stats('geo')), d=r.data || {}, items=d.ciudades || []
  return <Card title="Distribución geográfica" resource={r} n={d.ubicados} wide definition="Solo usuarios con consentimiento y coordenadas. Ciudades agrupadas por centroide a dos decimales. Se suprimen grupos con menos de cinco personas. El área del círculo es proporcional al total." headers={['Ciudad','Estado','País','Latitud','Longitud','Usuarios']} rows={items.map(v=>[v.ciudad,v.estado,v.pais,num(v.latitud),num(v.longitud),num(v.total)])}
    before={r.data && <p className="note">Ubicados {num(d.ubicados)} · Sin coordenadas {num(d.sin_coordenadas)} · Sin consentimiento {num(d.sin_consentimiento)} · Suprimidos {num(d.suprimidos)}</p>}><Suspense fallback={<p role="status">Cargando mapa…</p>}><CityMap cities={items}/></Suspense></Card>
}
function Near() {
  const r=useResource(stats('proximos-inactivos?limit=10'))
  return <Card title="Próximos a inactivo" resource={r} n={r.data?.length} wide definition="Usuarios en riesgo ordenados por días sin actividad, de mayor a menor. Días restantes = 61 − días desde la última actividad a la fecha de referencia. Es una regla observada." headers={['ID de usuario','Plataforma','Interés','Días sin actividad','Días restantes']} rows={(r.data || []).map(v=>[<code>{v.id_usuario}</code>,<Label id={v.plataforma}/>,<Label id={v.interes}/>,num(v.dias),num(v.dias_restantes)])}/>
}
export default function History() {
  return <><div className="section-title"><h2>Histórico</h2><span>Datos del padrón en Capella</span></div><div className="grid"><Summary/>{[['plataforma','plataforma'],['interes','interés'],['edad','edad']].map(([name,label])=><Dimension key={name} {...{name,label}}/>)}<Monthly/><Risk/><Geo/><Near/></div></>
}
