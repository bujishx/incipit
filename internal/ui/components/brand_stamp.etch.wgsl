// etch:shader name=brand_stamp blend=premul textures=1

struct Params {
    drawn: f32,
}

fn brand_hash(p: vec2<f32>) -> f32 {
    var q = fract(p * vec2<f32>(123.34, 456.21));
    let d = dot(q, q + vec2<f32>(45.32));
    q = q + vec2<f32>(d);
    return fract(q.x * q.y);
}

fn brand_noise(p: vec2<f32>) -> f32 {
    let i = floor(p);
    let f = fract(p);
    let u = f * f * (vec2<f32>(3.0) - 2.0 * f);
    return mix(
        mix(brand_hash(i), brand_hash(i + vec2<f32>(1.0, 0.0)), u.x),
        mix(brand_hash(i + vec2<f32>(0.0, 1.0)), brand_hash(i + vec2<f32>(1.0, 1.0)), u.x),
        u.y
    );
}

fn etch_main(frag: EtchFrag, p: Params) -> vec4<f32> {
    let uv = frag.uv;
    let cover = etch_sample(0, uv).a;
    let drawn = p.drawn;
    var reached = 1.0;
    if (drawn < 1.0) {
        let fibre = 0.65 * brand_noise(uv * 6.0) + 0.35 * brand_noise(uv * 17.0 + vec2<f32>(3.1));
        let front = drawn * 1.6 - 0.3 - (0.55 * uv.x + 0.45 * (1.0 - uv.y) + (fibre - 0.5) * 0.4);
        reached = smoothstep(0.0, 0.07, front);
    }
    return frag.color * (cover * reached);
}
