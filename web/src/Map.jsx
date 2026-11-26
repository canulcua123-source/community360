import React,{useEffect,useRef,useState} from 'react'
import L from 'leaflet'
import 'leaflet/dist/leaflet.css'
import {num} from './data'
import {Table} from './display'

export default function CityMap({cities}) {
  const el=useRef(null), [failed,setFailed]=useState(false), [attempt,setAttempt]=useState(0)
  useEffect(()=>{
    const map=L.map(el.current,{scrollWheelZoom:false,attributionControl:false})
    const tiles=L.tileLayer('https://tile.openstreetmap.org/{z}/{x}/{y}.png',{maxZoom:19})
    tiles.on('tileerror',()=>setFailed(true)).addTo(map)
    const bounds=[]
    for (const city of cities) {
      if (![city.latitud,city.longitud,city.total].every(Number.isFinite)) continue
      const xy=[city.latitud,city.longitud], label=document.createElement('span')
      label.textContent=[city.ciudad,city.estado,city.pais].filter(Boolean).join(', ')+' · '+num(city.total)+' usuarios'
      L.circleMarker(xy,{radius:2*Math.sqrt(city.total),className:'city-marker',weight:1,fillOpacity:.65}).addTo(map).bindTooltip(label)
      bounds.push(xy)
    }
    if (bounds.length) map.fitBounds(bounds,{padding:[24,24],maxZoom:10})
    else map.fitWorld()
    return ()=>map.remove()
  },[cities,attempt])
  return <>{failed && <><p role="status">No se pudieron cargar todas las teselas. <button onClick={()=>{setFailed(false);setAttempt(attempt+1)}}>Reintentar mapa</button></p><Table title="Ciudades del mapa" headers={['Ciudad','Estado','País','Usuarios']} rows={cities.map(c=>[c.ciudad,c.estado,c.pais,num(c.total)])}/></>}<div ref={el} className="map" aria-label="Usuarios agrupados por ciudad"/><p className="attribution">© <a href="https://www.openstreetmap.org/copyright">OpenStreetMap contributors</a></p></>
}
