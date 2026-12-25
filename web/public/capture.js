// Mikrofonun ham örneklerini sayfaya yollar; ses işleme iş parçacığında çalışır.
registerProcessor('capture', class extends AudioWorkletProcessor {
  process([input]) {
    if (input[0]) this.port.postMessage(input[0].slice())
    return true
  }
})
