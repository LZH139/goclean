// src/main.tsx
import React from 'react'
import ReactDOM from 'react-dom/client'
import {BrowserRouter, Routes, Route} from 'react-router-dom'
import './index.css'
import Overview from './pages/Overview/Overview'
import CleanIdentical from './pages/Clean/IdenticalFiles.tsx'
// import CleanSimilar from './pages/CleanSimilar'
// import CleanLarge from './pages/CleanLarge'
// import Exit from './pages/Exit'

ReactDOM.createRoot(document.getElementById('root')!).render(
    <React.StrictMode>
        <BrowserRouter>
            <Routes>
                <Route path="/x" element={<Overview/>}/>
                {/*<Route path="/overview" element={<Overview />} />*/}
                <Route path="/" element={<CleanIdentical/>}/>
                {/*<Route path="/clean-similar" element={<CleanSimilar />} />*/}
                {/*<Route path="/clean-large" element={<CleanLarge />} />*/}
                {/*<Route path="/exit" element={<Exit />} />*/}
            </Routes>
        </BrowserRouter>
    </React.StrictMode>,
)
