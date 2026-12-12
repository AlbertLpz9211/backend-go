// Arranque de la aplicación: estilos de Bootstrap, enrutador y proveedor de sesión.
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import 'bootstrap/dist/css/bootstrap.min.css'
import 'bootstrap/dist/js/bootstrap.bundle.min.js'
import { App } from './App'
import { SesionProveedor } from './sesion/SesionContexto'

const raiz = document.getElementById('raiz')
if (!raiz) {
  throw new Error('No se encontró el elemento #raiz')
}

createRoot(raiz).render(
  <BrowserRouter>
    <SesionProveedor>
      <App />
    </SesionProveedor>
  </BrowserRouter>,
)
