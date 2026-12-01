// Rutas de la aplicación. El enrutador y el proveedor de sesión viven en main.tsx.
import { Navigate, Route, Routes } from 'react-router-dom'
import { BarraNavegacion } from './componentes/BarraNavegacion'
import { DetalleTareaPagina } from './paginas/DetalleTareaPagina'
import { EditarTareaPagina } from './paginas/EditarTareaPagina'
import { EstadoApiPagina } from './paginas/EstadoApiPagina'
import { LoginPagina } from './paginas/LoginPagina'
import { NoEncontradaPagina } from './paginas/NoEncontradaPagina'
import { NuevaTareaPagina } from './paginas/NuevaTareaPagina'
import { RegistroPagina } from './paginas/RegistroPagina'
import { TableroPagina } from './paginas/TableroPagina'
import { TareasPagina } from './paginas/TareasPagina'
import { RutaProtegida } from './sesion/RutaProtegida'

export function App() {
  return (
    <>
      <BarraNavegacion />
      <main className="container py-4">
        <Routes>
          <Route path="/" element={<Navigate to="/tareas" replace />} />
          <Route
            path="/tareas"
            element={
              <RutaProtegida>
                <TareasPagina />
              </RutaProtegida>
            }
          />
          <Route
            path="/tareas/nueva"
            element={
              <RutaProtegida>
                <NuevaTareaPagina />
              </RutaProtegida>
            }
          />
          <Route
            path="/tareas/:id"
            element={
              <RutaProtegida>
                <DetalleTareaPagina />
              </RutaProtegida>
            }
          />
          <Route
            path="/tareas/:id/editar"
            element={
              <RutaProtegida>
                <EditarTareaPagina />
              </RutaProtegida>
            }
          />
          <Route
            path="/tablero"
            element={
              <RutaProtegida>
                <TableroPagina />
              </RutaProtegida>
            }
          />
          <Route path="/estado" element={<EstadoApiPagina />} />
          <Route path="/login" element={<LoginPagina />} />
          <Route path="/registro" element={<RegistroPagina />} />
          <Route path="*" element={<NoEncontradaPagina />} />
        </Routes>
      </main>
    </>
  )
}
