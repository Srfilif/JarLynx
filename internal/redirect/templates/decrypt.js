// Descifra un enlace privado E2EE en el navegador y navega al destino.
// La clave llega en el fragmento de la URL (#k=...), que nunca se envía
// al servidor. Se sirve como archivo externo para cumplir la CSP estricta
// de la página intermedia (script-src 'self').
(function () {
    'use strict';

    var app = document.getElementById('e2ee-app');
    if (!app) return;

    var fragment = window.location.hash.substring(1);
    var params = new URLSearchParams(fragment);
    var keyB64 = params.get('k');

    if (!keyB64) {
        showError('Decryption key not found in URL. Please use the full link including the #k=... fragment.');
        return;
    }

    // Limpiar el fragmento de la barra de direcciones (best effort).
    try {
        history.replaceState(null, '', window.location.pathname);
    } catch (e) {
        // Ignorar
    }

    decryptAndNavigate(keyB64, app.dataset.ciphertext, app.dataset.nonce)
        .catch(function (err) { showError(err.message); });

    async function decryptAndNavigate(keyB64, ciphertextB64, nonceB64) {
        var key = base64ToBytes(keyB64);
        var ciphertext = base64ToBytes(ciphertextB64);
        var nonce = base64ToBytes(nonceB64);

        var cryptoKey = await window.crypto.subtle.importKey(
            'raw', key, { name: 'AES-GCM' }, false, ['decrypt']
        );

        var plaintext = await window.crypto.subtle.decrypt(
            { name: 'AES-GCM', iv: nonce },
            cryptoKey, ciphertext
        );

        var decoder = new TextDecoder();
        var data = JSON.parse(decoder.decode(plaintext));

        var url = data.destination;
        if (!url || (!url.startsWith('https://') && !url.startsWith('http://'))) {
            throw new Error('Invalid destination URL');
        }

        window.location.href = url;
    }

    function base64ToBytes(b64) {
        var str = b64.replace(/-/g, '+').replace(/_/g, '/');
        switch (str.length % 4) {
            case 2: str += '=='; break;
            case 3: str += '='; break;
        }
        var binary = atob(str);
        var bytes = new Uint8Array(binary.length);
        for (var i = 0; i < binary.length; i++) {
            bytes[i] = binary.charCodeAt(i);
        }
        return bytes;
    }

    function showError(msg) {
        var el = document.getElementById('error');
        var loading = document.getElementById('loading');
        if (loading) loading.style.display = 'none';
        if (el) {
            el.textContent = msg;
            el.style.display = 'block';
        }
    }
})();
